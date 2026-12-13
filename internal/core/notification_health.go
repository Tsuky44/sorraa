package core

import (
	"strconv"
	"time"
)

// HealthMessage is a message a connection was sent for a health problem,
// which the return to health changes (ADR 0071).
type HealthMessage struct {
	NotificationID int64
	// EventID is the event of the problem it told.
	EventID int64
	// Ref is what the service knows the message by.
	Ref string
}

// HealthOutage is the time the installation was degraded for, from its first
// problem to its return to health.
type HealthOutage struct {
	// EventID is the event of its first problem, 0 when the history holds
	// none.
	EventID int64
	Began   time.Time
}

// Holds reports whether the event of a problem is one of the outage.
func (o HealthOutage) Holds(eventID int64) bool {
	return o.EventID != 0 && eventID >= o.EventID
}

// HealthProblemNotification is the message of a health problem, which the
// return to health will change.
func HealthProblemNotification(problem DeliveredEvent, language string) NotificationMessage {
	message := NotificationOf(problem, language)
	message.LiveKey = "health-" + strconv.FormatInt(problem.ID, 10)

	return message
}

// HealthRestoredNotification is the message of a return to health: the
// problems that are over, as the message of their event says them, left out
// when empty, and how long they lasted, left out when since is zero.
func HealthRestoredNotification(restored DeliveredEvent, problems string, since time.Time, language string) NotificationMessage {
	message := NotificationOf(restored, language)
	w := messageWords[message.Language]
	if problems != "" {
		words := messageWriter{language: message.Language, w: w, event: restored}
		message.Fields = append(message.Fields, MessageField{Name: w["health.problem"], Value: words.healthIssues(problems)})
	}
	if lasted := restored.At.Sub(since); !since.IsZero() && lasted >= 0 {
		message.Fields = append(message.Fields, MessageField{Name: w["health.lasted"], Value: formatTook(lasted)})
	}

	return message
}
