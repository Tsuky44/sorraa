package core

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Notifications (EF-42, ADR 0043): connections that tell a service what
// happens to the library, following the history as webhooks do.
const (
	maxNotificationNameLength = 100
	// maxNotificationValueLength bounds a setting or a secret that states no
	// bound of its own.
	maxNotificationValueLength = 500

	// NotificationBacklog is how old an event may be when its turn comes and
	// still be told to a person; older ones are passed over.
	NotificationBacklog = 6 * time.Hour
)

// The keys of the fields a service of a person may have: the language of
// its messages, whether they show the poster of the title, the address of
// sorraa their titles link to, and whether a grab is one message that
// follows its download (ADR 0053).
const (
	FieldKeyLanguage = "language"
	FieldKeyPoster   = "poster"
	FieldKeyAddress  = "sorraaUrl"
	FieldKeyLive     = "live"
)

// NotificationProvider names the service a notification speaks to.
type NotificationProvider string

// NotificationCategory groups the services in the list a person picks from.
type NotificationCategory string

// The categories of services.
const (
	NotificationChat    NotificationCategory = "chat"
	NotificationPush    NotificationCategory = "push"
	NotificationEmail   NotificationCategory = "email"
	NotificationMachine NotificationCategory = "machine"
)

// FieldKind is what a field of a service holds.
type FieldKind string

// The kinds of field.
const (
	FieldText    FieldKind = "text"
	FieldURL     FieldKind = "url"
	FieldNumber  FieldKind = "number"
	FieldChoice  FieldKind = "choice"
	FieldBoolean FieldKind = "boolean"
)

// NotificationField is one setting of a service.
type NotificationField struct {
	Key  string
	Kind FieldKind
	// Secret fields are sealed at rest and never returned.
	Secret   bool
	Required bool
	// Multiline fields are written on several lines.
	Multiline bool
	// Choices are the values of a FieldChoice.
	Choices []string
	// Default is the value a missing field has.
	Default string
	// Min and Max bound a FieldNumber.
	Min, Max int
	// MaxLength bounds the value; 0 means maxNotificationValueLength.
	MaxLength int
}

// NotificationSchema is what a service takes (ADR 0043). It lives with the
// connector of the service.
type NotificationSchema struct {
	Provider NotificationProvider
	// Name is how the service is called.
	Name     string
	Category NotificationCategory
	// WholeHistory is true for a service read by a machine: it is told every
	// event, however old. A person's service is told of the last
	// NotificationBacklog only.
	WholeHistory bool
	// Events are the kinds of event the service can be given.
	Events []EventKind
	Fields []NotificationField
}

// Field returns the field of a key.
func (s NotificationSchema) Field(key string) (NotificationField, bool) {
	i := slices.IndexFunc(s.Fields, func(field NotificationField) bool { return field.Key == key })
	if i < 0 {
		return NotificationField{}, false
	}

	return s.Fields[i], true
}

// PersonEvents are the events a person's service can be given: what is done
// to the library and its health, and the requests made and served (ADR
// 0053); not the searches that found nothing, which are for a companion.
func PersonEvents() []EventKind {
	return []EventKind{
		EventRequested, EventGrabbed, EventImported, EventUpgraded, EventDownloadFailed, EventDownloadStuck, EventImportFailed,
		EventRequestChanged, EventRenamed, EventDeleted, EventHealthDegraded, EventHealthRestored,
	}
}

// Tells reports whether the service tells an event it is given: a person is
// told a change of a request only once the request is wholly served (ADR
// 0053), and a run over the library by its summary (ADR 0075, 0076); a
// machine is told every change and every file.
func (s NotificationSchema) Tells(event DeliveredEvent) bool {
	// A rename of the library, or a removal of tidy findings, is told a
	// person in one message, a machine file by file (ADR 0075, 0076).
	switch {
	case event.Kind == EventLibraryRenamed || event.Kind == EventLibraryTidied || event.Kind == EventExistingImported:
		return !s.WholeHistory
	case event.Bulk:
		return s.WholeHistory
	}
	if s.WholeHistory || event.Kind != EventRequestChanged {
		return true
	}

	return RequestStateOf(event.Message) == RequestAvailable
}

// Notification is a connection to a service (EF-42).
type Notification struct {
	ID       int64
	Name     string
	Provider NotificationProvider
	// Settings are the fields that are not secret, by key.
	Settings map[string]string
	// Secrets are the secret fields, by key: sealed wherever they are kept
	// (NF-05, ADR 0014), in clear only in what is handed to a connector.
	Secrets map[string]string
	// Events are the kinds of event delivered; none means all those the
	// service takes.
	Events  []EventKind
	Enabled bool
	// Cursor is the last event of the history the connection went through.
	Cursor int64
	// LastError says why the last delivery failed; empty when it did not.
	LastError string
}

// Wants reports whether the connection is given events of the kind, within
// those its service takes.
func (n Notification) Wants(schema NotificationSchema, kind EventKind) bool {
	// The summary of a run over the library goes where its files would: a
	// removal of tidy findings deletes files, and imports those it replaces
	// them by.
	switch kind {
	case EventLibraryRenamed:
		kind = EventRenamed
	case EventLibraryTidied:
		return n.Wants(schema, EventDeleted) || n.Wants(schema, EventImported)
	case EventExistingImported:
		kind = EventImported
	}
	if !slices.Contains(schema.Events, kind) {
		return false
	}

	return len(n.Events) == 0 || slices.Contains(n.Events, kind)
}

// Setting returns the value of a setting, or the default of its field.
func (n Notification) Setting(schema NotificationSchema, key string) string {
	if value, ok := n.Settings[key]; ok && value != "" {
		return value
	}
	field, _ := schema.Field(key)

	return field.Default
}

// NotificationDraft is a connection as its administrator states it. Secrets
// holds the secrets typed: a key with a value sets it, a key with an empty
// value clears an optional one, a key left out keeps the one there is.
type NotificationDraft struct {
	Name     string
	Provider NotificationProvider
	Settings map[string]string
	Secrets  map[string]string
	Events   []EventKind
	Enabled  bool
}

// NewNotification checks a draft against the schema of its service. kept
// holds the secrets the connection already has, sealed, by key; the result
// holds the secrets of the draft in clear next to the kept ones, still
// sealed, so that the caller seals the new ones only. sealedKeys lists the
// keys whose value in the result is a kept, sealed one. Errors wrap
// ErrInvalid.
func NewNotification(draft NotificationDraft, schema NotificationSchema, kept map[string]string) (n Notification, sealedKeys []string, err error) {
	name := strings.TrimSpace(draft.Name)
	if name == "" || len(name) > maxNotificationNameLength {
		return Notification{}, nil, fmt.Errorf("%w: a notification needs a name of at most %d characters", ErrInvalid, maxNotificationNameLength)
	}
	if draft.Provider != schema.Provider {
		return Notification{}, nil, fmt.Errorf("%w: unknown service %q", ErrInvalid, draft.Provider)
	}

	settings := map[string]string{}
	for key, value := range draft.Settings {
		field, ok := schema.Field(key)
		if !ok || field.Secret {
			return Notification{}, nil, fmt.Errorf("%w: %s takes no setting %q", ErrInvalid, schema.Name, key)
		}
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if err := field.check(value); err != nil {
			return Notification{}, nil, err
		}
		settings[key] = value
	}

	secrets := map[string]string{}
	for key, value := range kept {
		if field, ok := schema.Field(key); ok && field.Secret {
			secrets[key] = value
			sealedKeys = append(sealedKeys, key)
		}
	}
	for key, value := range draft.Secrets {
		field, ok := schema.Field(key)
		if !ok || !field.Secret {
			return Notification{}, nil, fmt.Errorf("%w: %s takes no secret %q", ErrInvalid, schema.Name, key)
		}
		sealedKeys = slices.DeleteFunc(sealedKeys, func(other string) bool { return other == key })
		if strings.TrimSpace(value) == "" {
			delete(secrets, key)

			continue
		}
		if !field.Multiline {
			value = strings.TrimSpace(value)
		}
		if err := field.check(value); err != nil {
			return Notification{}, nil, err
		}
		secrets[key] = value
	}

	for _, field := range schema.Fields {
		present := settings[field.Key] != ""
		if field.Secret {
			present = secrets[field.Key] != ""
		}
		if field.Required && !present && field.Default == "" {
			return Notification{}, nil, fmt.Errorf("%w: %s needs %q", ErrInvalid, schema.Name, field.Key)
		}
	}

	for _, kind := range draft.Events {
		if !slices.Contains(schema.Events, kind) {
			return Notification{}, nil, fmt.Errorf("%w: %s is not given the event %q", ErrInvalid, schema.Name, kind)
		}
	}
	events := slices.Clone(draft.Events)
	slices.Sort(events)
	slices.Sort(sealedKeys)

	return Notification{
		Name:     name,
		Provider: draft.Provider,
		Settings: settings,
		Secrets:  secrets,
		Events:   slices.Compact(events),
		Enabled:  draft.Enabled,
	}, sealedKeys, nil
}

// check tells whether a value suits the field. The error never quotes a
// secret value.
func (f NotificationField) check(value string) error {
	limit := f.MaxLength
	if limit == 0 {
		limit = maxNotificationValueLength
	}
	if len(value) > limit {
		return fmt.Errorf("%w: %q is at most %d characters", ErrInvalid, f.Key, limit)
	}
	switch f.Kind {
	case FieldURL:
		address, err := url.Parse(value)
		if err != nil || (address.Scheme != "http" && address.Scheme != "https") || address.Host == "" {
			return fmt.Errorf("%w: %q is an address that starts with http:// or https://", ErrInvalid, f.Key)
		}
		if address.User != nil {
			return fmt.Errorf("%w: %q carries no credentials: they have their own fields", ErrInvalid, f.Key)
		}
	case FieldNumber:
		number, err := strconv.Atoi(value)
		if err != nil || number < f.Min || number > f.Max {
			return fmt.Errorf("%w: %q is a whole number from %d to %d", ErrInvalid, f.Key, f.Min, f.Max)
		}
	case FieldChoice:
		if !slices.Contains(f.Choices, value) {
			return fmt.Errorf("%w: %q is one of %s", ErrInvalid, f.Key, strings.Join(f.Choices, ", "))
		}
	case FieldBoolean:
		if value != "true" && value != "false" {
			return fmt.Errorf("%w: %q is true or false", ErrInvalid, f.Key)
		}
	case FieldText:
		if !f.Multiline && strings.ContainsAny(value, "\r\n") {
			return fmt.Errorf("%w: %q is on one line", ErrInvalid, f.Key)
		}
	}

	return nil
}
