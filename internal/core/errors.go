package core

import "errors"

// Domain errors. The API maps each of them to one HTTP status and one stable
// problem code, in a single place.
var (
	// ErrInvalid reports input that can never be accepted as given.
	ErrInvalid = errors.New("invalid input")
	// ErrMediaNotFound reports a media that is not in the library.
	ErrMediaNotFound = errors.New("media not found")
	// ErrUnitNotFound reports a unit that its media does not have.
	ErrUnitNotFound = errors.New("unit not found")
	// ErrRootFolderNotFound reports a root folder that is not declared.
	ErrRootFolderNotFound = errors.New("root folder not found")
	// ErrRootFolderExists reports a path that is already a root folder.
	ErrRootFolderExists = errors.New("root folder already declared")
	// ErrRootFolderInUse reports a root folder that still holds a version of
	// a media.
	ErrRootFolderInUse = errors.New("root folder in use")
	// ErrQualityProfileNotFound reports a quality profile that does not exist.
	ErrQualityProfileNotFound = errors.New("quality profile not found")
	// ErrQualityProfileInUse reports a quality profile that a version of a
	// media still uses.
	ErrQualityProfileInUse = errors.New("quality profile in use")
	// ErrCustomFormatNotFound reports a custom format that does not exist.
	ErrCustomFormatNotFound = errors.New("custom format not found")
	// ErrCustomFormatExists reports a name another custom format has.
	ErrCustomFormatExists = errors.New("custom format name already used")
	// ErrFormatLadderNotFound reports a format ladder that does not exist.
	ErrFormatLadderNotFound = errors.New("format ladder not found")
	// ErrFormatLadderExists reports a name another format ladder has.
	ErrFormatLadderExists = errors.New("format ladder name already used")
	// ErrQualityProfilePresetNotFound reports a quality profile preset that
	// does not exist.
	ErrQualityProfilePresetNotFound = errors.New("quality profile preset not found")
	// ErrIndexerNotFound reports an indexer that is not declared.
	ErrIndexerNotFound = errors.New("indexer not found")
	// ErrIndexerExists reports a name another indexer has.
	ErrIndexerExists = errors.New("indexer name already used")
	// ErrIndexerUnreachable reports an indexer that did not answer.
	ErrIndexerUnreachable = errors.New("indexer unreachable")
	// ErrIndexerUnauthorized reports an indexer that refused the API key.
	ErrIndexerUnauthorized = errors.New("indexer refused the API key")
	// ErrIndexerLimited reports an indexer whose call limit is reached, its
	// own or the one set here.
	ErrIndexerLimited = errors.New("indexer call limit reached")
	// ErrIndexerInvalidResponse reports an answer that is not what the
	// protocol of the indexer says.
	ErrIndexerInvalidResponse = errors.New("indexer answered something unexpected")
	// ErrIndexerKeyUnreadable reports an API key that can no longer be
	// opened: the secret key changed, and the API key has to be entered again.
	ErrIndexerKeyUnreadable = errors.New("indexer API key cannot be read: enter it again")
	// ErrDownloadClientNotFound reports a download client that is not
	// declared.
	ErrDownloadClientNotFound = errors.New("download client not found")
	// ErrDownloadClientExists reports a name another download client has.
	ErrDownloadClientExists = errors.New("download client name already used")
	// ErrNoDownloadClient reports that no enabled download client speaks
	// the protocol of a release.
	ErrNoDownloadClient = errors.New("no download client for this protocol")
	// ErrDownloadClientFull reports a download client that has as many
	// downloads under way as its limit allows: nothing more is handed to it
	// by itself (ADR 0055).
	ErrDownloadClientFull = errors.New("download client at its limit of downloads under way")
	// ErrDownloadClientUnreachable reports a download client that did not
	// answer.
	ErrDownloadClientUnreachable = errors.New("download client unreachable")
	// ErrDownloadClientUnauthorized reports a download client that refused
	// the user name and the password.
	ErrDownloadClientUnauthorized = errors.New("download client refused the credentials")
	// ErrDownloadClientRejected reports a download client that refused
	// what it was handed.
	ErrDownloadClientRejected = errors.New("download client refused the release")
	// ErrDownloadClientInvalidResponse reports an answer that is not what
	// the download client is known to give.
	ErrDownloadClientInvalidResponse = errors.New("download client answered something unexpected")
	// ErrDownloadClientPasswordUnreadable reports a password that can no
	// longer be opened: the secret key changed.
	ErrDownloadClientPasswordUnreadable = errors.New("download client password cannot be read: enter it again")
	// ErrReleaseExpired reports a found release that is no longer known:
	// the search has to be made again.
	ErrReleaseExpired = errors.New("release no longer known: search again")
	// ErrGrabNotFound reports a grab that does not exist.
	ErrGrabNotFound = errors.New("grab not found")
	// ErrGrabNotActive reports a grab that already came to its end.
	ErrGrabNotActive = errors.New("grab already ended")
	// ErrEventNotFound reports an event the history does not hold.
	ErrEventNotFound = errors.New("event not found")
	// ErrGrabImporting reports a grab whose import is under way.
	ErrGrabImporting = errors.New("grab being imported")
	// ErrBlockedReleaseNotFound reports a release that is not on the
	// blocklist.
	ErrBlockedReleaseNotFound = errors.New("blocked release not found")
	// ErrPathMappingNotFound reports a path mapping that does not exist.
	ErrPathMappingNotFound = errors.New("path mapping not found")
	// ErrPathMappingExists reports a remote path a download client already
	// maps.
	ErrPathMappingExists = errors.New("remote path already mapped for this download client")
	// ErrNotEnoughSpace reports a volume with less room than a download or
	// an import needs.
	ErrNotEnoughSpace = errors.New("not enough disk space")
	// ErrGrabNotImportable reports a grab there is nothing to import of:
	// its download is not complete, or was imported already.
	ErrGrabNotImportable = errors.New("grab cannot be imported")
	// ErrGrabNotFollowable reports a grab that cannot be followed again
	// (ADR 0061): it is neither failed nor missing, or its client reports
	// its download failed.
	ErrGrabNotFollowable = errors.New("grab cannot be followed again")
	// ErrGrabNotStuck reports a grab that is not stuck (ADR 0066): its
	// search cannot be relaunched.
	ErrGrabNotStuck = errors.New("grab is not stuck")
	// ErrGrabUnderWay reports that another grab is under way for the same
	// film, season or episode.
	ErrGrabUnderWay = errors.New("another grab is under way for it")
	// ErrDownloadNotListed reports a download its client no longer lists.
	ErrDownloadNotListed = errors.New("download no longer in its client")
	// ErrVersionNotFound reports a version that its media does not have.
	ErrVersionNotFound = errors.New("version not found")
	// ErrQualityProfileExists reports a name another quality profile has.
	ErrQualityProfileExists = errors.New("quality profile name already used")
	// ErrTrashedFileNotFound reports a path the trash of a root folder does
	// not hold (ADR 0056).
	ErrTrashedFileNotFound = errors.New("file not found in the trash")
	// ErrMediaFileNotFound reports a file a media does not hold.
	ErrMediaFileNotFound = errors.New("media file not found")
	// ErrFolderNotFound reports a path that is not a directory on disk.
	ErrFolderNotFound = errors.New("folder not found on disk")
	// ErrFolderNotBrowsable reports a folder of the server the folder
	// browser does not show: a pseudo file system, a hidden folder (ADR 0041).
	ErrFolderNotBrowsable = errors.New("folder not browsable")
	// ErrMediaExists reports a title that is already in the library.
	ErrMediaExists = errors.New("media already in library")
	// ErrRequestNotFound reports a request that does not exist.
	ErrRequestNotFound = errors.New("request not found")
	// ErrWebhookNotFound reports a webhook that does not exist.
	ErrWebhookNotFound = errors.New("webhook not found")
	// ErrWebhookExists reports a name another webhook has.
	ErrWebhookExists = errors.New("webhook name already used")
	// ErrCleanupRuleNotFound reports a cleanup rule that does not exist.
	ErrCleanupRuleNotFound = errors.New("cleanup rule not found")
	// ErrCleanupRuleExists reports a name another cleanup rule has.
	ErrCleanupRuleExists = errors.New("cleanup rule name already used")
	// ErrLibraryFilterNotFound reports a saved filter of the library that
	// does not exist.
	ErrLibraryFilterNotFound = errors.New("library filter not found")
	// ErrLibraryFilterExists reports a name another saved filter has.
	ErrLibraryFilterExists = errors.New("library filter name already used")
	// ErrActivityFilterNotFound reports a saved filter of the activity that
	// does not exist.
	ErrActivityFilterNotFound = errors.New("activity filter not found")
	// ErrActivityFilterExists reports a name another saved filter of the
	// same tab has.
	ErrActivityFilterExists = errors.New("activity filter name already used in its tab")
	// ErrDecisionNotFound reports a unit the engine never looked for.
	ErrDecisionNotFound = errors.New("no decision recorded for the unit")
	// ErrWebhookDelivery reports a delivery the receiver did not accept or
	// that did not reach it.
	ErrWebhookDelivery = errors.New("webhook delivery failed")
	// ErrWebhookSecretUnreadable reports a secret that can no longer be
	// opened: the secret key changed, and the secret has to be entered again.
	ErrWebhookSecretUnreadable = errors.New("webhook secret cannot be read: enter it again")
	// ErrNotificationNotFound reports a notification that does not exist.
	ErrNotificationNotFound = errors.New("notification not found")
	// ErrNotificationExists reports a name another notification has.
	ErrNotificationExists = errors.New("notification name already used")
	// ErrNotificationDelivery reports a message the service did not accept
	// or that did not reach it. It never quotes an address or a token.
	ErrNotificationDelivery = errors.New("notification not delivered")
	// ErrNotificationMessageGone reports a message a service no longer has
	// and that cannot be changed any more (ADR 0053). It wraps
	// ErrNotificationDelivery where it is returned.
	ErrNotificationMessageGone = errors.New("the message no longer exists")
	// ErrNotificationSecretUnreadable reports a secret of a notification
	// that can no longer be opened: the secret key changed, and the secret
	// has to be entered again.
	ErrNotificationSecretUnreadable = errors.New("notification secret cannot be read: enter it again")
	// ErrAPIKeyNotFound reports an API key that does not exist.
	ErrAPIKeyNotFound = errors.New("API key not found")
	// ErrTidyScanNotFound reports that no tidy scan was started since the
	// service started.
	ErrTidyScanNotFound = errors.New("no tidy scan since the service started")
	// ErrTidyIgnoreNotFound reports an ignored tidy finding that does not
	// exist.
	ErrTidyIgnoreNotFound = errors.New("ignored tidy finding not found")
	// ErrRenameRunning reports a rename run asked for while another runs
	// (ADR 0073).
	ErrRenameRunning = errors.New("a rename of the library runs already")
	// ErrRenameRunNotFound reports that no rename run was started since the
	// service started.
	ErrRenameRunNotFound = errors.New("no rename run since the service started")
	// ErrTidyDeletionRunning refuses a removal of tidy findings while one
	// runs (ADR 0075).
	ErrTidyDeletionRunning = errors.New("a removal of tidy findings runs already")
	// ErrTidyDeletionNotFound: no such removal run since the service
	// started.
	ErrTidyDeletionNotFound = errors.New("no removal run since the service started")
	// ErrAPIKeyExists reports a name another API key has.
	ErrAPIKeyExists = errors.New("API key name already used")
	// ErrUnauthorized reports a call without the session or the API key it
	// needs.
	ErrUnauthorized = errors.New("API key or sign-in required")
	// ErrInvalidCredentials reports a username and password that match no
	// account.
	ErrInvalidCredentials = errors.New("invalid username or password")
	// ErrAccountExists reports a first account asked for when one exists.
	ErrAccountExists = errors.New("an account already exists")
	// ErrTitleNotFound reports a title the metadata source does not know.
	ErrTitleNotFound = errors.New("title not found in metadata source")
	// ErrPosterNotFound reports a poster the metadata source does not have.
	ErrPosterNotFound = errors.New("poster not found")
	// ErrMetadataUnavailable reports a metadata source that cannot answer
	// now: unreachable, rate limited, misconfigured or failing.
	ErrMetadataUnavailable = errors.New("metadata source unavailable")
	// ErrProbeUnavailable reports that the files cannot be probed at all:
	// the program that reads them is missing. A probe of one file that
	// fails is not this.
	ErrProbeUnavailable = errors.New("file probe unavailable")
)
