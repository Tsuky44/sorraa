package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/core"
)

// problems is the single place where a domain error becomes an HTTP status
// and a stable problem code. The first match wins.
var problems = []struct {
	err    error
	status int
	code   apigen.ProblemCode
	title  string
}{
	{core.ErrInvalid, http.StatusBadRequest, apigen.InvalidRequest, "Invalid request"},
	{core.ErrMediaNotFound, http.StatusNotFound, apigen.MediaNotFound, "Media not found"},
	{core.ErrRootFolderNotFound, http.StatusNotFound, apigen.RootFolderNotFound, "Root folder not found"},
	{core.ErrRootFolderExists, http.StatusConflict, apigen.RootFolderExists, "Root folder already declared"},
	{core.ErrRootFolderInUse, http.StatusConflict, apigen.RootFolderInUse, "Root folder in use"},
	{core.ErrFolderNotFound, http.StatusBadRequest, apigen.FolderNotFound, "Folder not found on disk"},
	{core.ErrTrashedFileNotFound, http.StatusNotFound, apigen.TrashedFileNotFound, "File not found in the trash"},
	{core.ErrMediaFileNotFound, http.StatusNotFound, apigen.MediaFileNotFound, "Media file not found"},
	{core.ErrFolderNotBrowsable, http.StatusBadRequest, apigen.FolderNotBrowsable, "Folder not shown by the folder browser"},
	{core.ErrQualityProfileNotFound, http.StatusNotFound, apigen.QualityProfileNotFound, "Quality profile not found"},
	{core.ErrQualityProfileInUse, http.StatusConflict, apigen.QualityProfileInUse, "Quality profile in use"},
	{core.ErrCustomFormatNotFound, http.StatusNotFound, apigen.CustomFormatNotFound, "Custom format not found"},
	{core.ErrCustomFormatExists, http.StatusConflict, apigen.CustomFormatExists, "Custom format name already used"},
	{core.ErrFormatLadderNotFound, http.StatusNotFound, apigen.FormatLadderNotFound, "Format ladder not found"},
	{core.ErrFormatLadderExists, http.StatusConflict, apigen.FormatLadderExists, "Format ladder name already used"},
	{core.ErrQualityProfilePresetNotFound, http.StatusNotFound, apigen.QualityProfilePresetNotFound, "Quality profile preset not found"},
	{core.ErrIndexerNotFound, http.StatusNotFound, apigen.IndexerNotFound, "Indexer not found"},
	{core.ErrIndexerExists, http.StatusConflict, apigen.IndexerExists, "Indexer name already used"},
	{core.ErrDownloadClientNotFound, http.StatusNotFound, apigen.DownloadClientNotFound, "Download client not found"},
	{core.ErrDownloadClientExists, http.StatusConflict, apigen.DownloadClientExists, "Download client name already used"},
	{core.ErrNoDownloadClient, http.StatusConflict, apigen.NoDownloadClient, "No download client for this protocol"},
	{core.ErrGrabNotFound, http.StatusNotFound, apigen.GrabNotFound, "Grab not found"},
	{core.ErrGrabNotActive, http.StatusConflict, apigen.GrabNotActive, "Grab already ended"},
	{core.ErrGrabImporting, http.StatusConflict, apigen.GrabImporting, "Grab being imported"},
	{core.ErrEventNotFound, http.StatusNotFound, apigen.EventNotFound, "Event not found"},
	{core.ErrBlockedReleaseNotFound, http.StatusNotFound, apigen.BlockedReleaseNotFound, "Blocked release not found"},
	{core.ErrGrabNotImportable, http.StatusConflict, apigen.GrabNotImportable, "Grab cannot be imported"},
	{core.ErrGrabNotFollowable, http.StatusConflict, apigen.GrabNotFollowable, "Grab cannot be followed again"},
	{core.ErrGrabNotStuck, http.StatusConflict, apigen.GrabNotStuck, "Grab is not stuck"},
	{core.ErrGrabUnderWay, http.StatusConflict, apigen.GrabUnderWay, "Another grab is under way"},
	{core.ErrDownloadNotListed, http.StatusConflict, apigen.DownloadNotInClient, "Download no longer in its client"},
	{core.ErrPathMappingNotFound, http.StatusNotFound, apigen.PathMappingNotFound, "Path mapping not found"},
	{core.ErrPathMappingExists, http.StatusConflict, apigen.PathMappingExists, "Remote path already mapped"},
	{core.ErrRemoteShareNotFound, http.StatusNotFound, apigen.RemoteShareNotFound, "Remote share not found"},
	{core.ErrRemoteShareExists, http.StatusConflict, apigen.RemoteShareExists, "Remote share name already used"},
	{core.ErrRemoteShareInUse, http.StatusConflict, apigen.RemoteShareInUse, "Remote share in use"},
	{core.ErrReleaseExpired, http.StatusGone, apigen.ReleaseExpired, "Release no longer known"},
	// What a service sorraa calls did wrong is a bad gateway, said in the
	// detail; the errors of the connectors carry no address and no secret.
	{core.ErrDownloadClientUnreachable, http.StatusBadGateway, apigen.DownloadClientUnavailable, "Download client unavailable"},
	{core.ErrDownloadClientUnauthorized, http.StatusBadGateway, apigen.DownloadClientUnavailable, "Download client unavailable"},
	{core.ErrDownloadClientRejected, http.StatusBadGateway, apigen.DownloadClientUnavailable, "Download client unavailable"},
	{core.ErrDownloadClientInvalidResponse, http.StatusBadGateway, apigen.DownloadClientUnavailable, "Download client unavailable"},
	{core.ErrDownloadClientPasswordUnreadable, http.StatusBadGateway, apigen.DownloadClientUnavailable, "Download client unavailable"},
	{core.ErrRemoteShareUnreachable, http.StatusBadGateway, apigen.RemoteShareUnavailable, "Remote share unavailable"},
	{core.ErrRemoteShareUnauthorized, http.StatusBadGateway, apigen.RemoteShareUnavailable, "Remote share unavailable"},
	{core.ErrRemoteShareHostKeyChanged, http.StatusBadGateway, apigen.RemoteShareUnavailable, "Remote share unavailable"},
	{core.ErrRemoteSharePasswordUnreadable, http.StatusBadGateway, apigen.RemoteShareUnavailable, "Remote share unavailable"},
	{core.ErrIndexerUnreachable, http.StatusBadGateway, apigen.IndexerUnavailable, "Indexer unavailable"},
	{core.ErrIndexerUnauthorized, http.StatusBadGateway, apigen.IndexerUnavailable, "Indexer unavailable"},
	{core.ErrIndexerLimited, http.StatusBadGateway, apigen.IndexerUnavailable, "Indexer unavailable"},
	{core.ErrIndexerInvalidResponse, http.StatusBadGateway, apigen.IndexerUnavailable, "Indexer unavailable"},
	{core.ErrIndexerKeyUnreadable, http.StatusBadGateway, apigen.IndexerUnavailable, "Indexer unavailable"},
	{core.ErrVersionNotFound, http.StatusNotFound, apigen.VersionNotFound, "Version not found"},
	{core.ErrQualityProfileExists, http.StatusConflict, apigen.QualityProfileExists, "Quality profile name already used"},
	{core.ErrUnitNotFound, http.StatusNotFound, apigen.UnitNotFound, "Unit not found"},
	{core.ErrPosterNotFound, http.StatusNotFound, apigen.PosterNotFound, "Poster not found"},
	{core.ErrTitleNotFound, http.StatusNotFound, apigen.TitleNotFound, "Title not found in the metadata source"},
	{core.ErrMediaExists, http.StatusConflict, apigen.MediaExists, "Media already in the library"},
	{core.ErrRequestNotFound, http.StatusNotFound, apigen.RequestNotFound, "Request not found"},
	{core.ErrWebhookNotFound, http.StatusNotFound, apigen.WebhookNotFound, "Webhook not found"},
	{core.ErrWebhookExists, http.StatusConflict, apigen.WebhookExists, "Webhook name already used"},
	{core.ErrNotificationNotFound, http.StatusNotFound, apigen.NotificationNotFound, "Notification not found"},
	{core.ErrNotificationExists, http.StatusConflict, apigen.NotificationExists, "Notification name already used"},
	{core.ErrCleanupRuleNotFound, http.StatusNotFound, apigen.CleanupRuleNotFound, "Cleanup rule not found"},
	{core.ErrCleanupRuleExists, http.StatusConflict, apigen.CleanupRuleExists, "Cleanup rule name already used"},
	{core.ErrLibraryFilterNotFound, http.StatusNotFound, apigen.LibraryFilterNotFound, "Library filter not found"},
	{core.ErrLibraryFilterExists, http.StatusConflict, apigen.LibraryFilterExists, "Library filter name already used"},
	{core.ErrActivityFilterNotFound, http.StatusNotFound, apigen.ActivityFilterNotFound, "Activity filter not found"},
	{core.ErrActivityFilterExists, http.StatusConflict, apigen.ActivityFilterExists, "Activity filter name already used in its tab"},
	{core.ErrAPIKeyNotFound, http.StatusNotFound, apigen.ApiKeyNotFound, "API key not found"},
	{core.ErrTidyScanNotFound, http.StatusNotFound, apigen.TidyScanNotFound, "No tidy scan since the service started"},
	{core.ErrTidyIgnoreNotFound, http.StatusNotFound, apigen.TidyIgnoreNotFound, "Ignored tidy finding not found"},
	{core.ErrRenameRunning, http.StatusConflict, apigen.RenameRunning, "A rename of the library runs already"},
	{core.ErrRenameRunNotFound, http.StatusNotFound, apigen.RenameRunNotFound, "No rename run since the service started"},
	{core.ErrTidyDeletionRunning, http.StatusConflict, apigen.TidyDeletionRunning, "A removal of tidy findings runs already"},
	{core.ErrTidyDeletionNotFound, http.StatusNotFound, apigen.TidyDeletionNotFound, "No removal run since the service started"},
	{core.ErrAPIKeyExists, http.StatusConflict, apigen.ApiKeyExists, "API key name already used"},
	{core.ErrUnauthorized, http.StatusUnauthorized, apigen.ApiKeyRequired, "API key or sign-in required"},
	{core.ErrInvalidCredentials, http.StatusUnauthorized, apigen.InvalidCredentials, "Invalid username or password"},
	{core.ErrAccountExists, http.StatusConflict, apigen.AccountExists, "An account already exists"},
	{core.ErrNotEnoughSpace, http.StatusInsufficientStorage, apigen.InsufficientSpace, "Not enough disk space"},
	{core.ErrMetadataUnavailable, http.StatusServiceUnavailable, apigen.MetadataUnavailable, "Metadata source unavailable"},
}

// errBadRequest marks a request the transport could not decode.
var errBadRequest = errors.New("malformed request")

func problemFor(err error) apigen.Problem {
	if errors.Is(err, errBadRequest) {
		return newProblem(http.StatusBadRequest, apigen.InvalidRequest, "Invalid request")
	}
	for _, known := range problems {
		if errors.Is(err, known.err) {
			return newProblem(known.status, known.code, known.title)
		}
	}

	return newProblem(http.StatusInternalServerError, apigen.InternalError, "Internal error")
}

func newProblem(status int, code apigen.ProblemCode, title string) apigen.Problem {
	return apigen.Problem{Type: "about:blank", Title: title, Status: status, Code: code}
}

// writeProblem answers a failed request. Expected failures carry their
// explanation; an unexpected one is logged and answered without detail, so
// that nothing internal reaches the client.
func writeProblem(logger *slog.Logger, w http.ResponseWriter, r *http.Request, err error) {
	problem := problemFor(err)
	if problem.Status >= http.StatusInternalServerError && problem.Code == apigen.InternalError {
		logger.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	} else {
		detail := err.Error()
		problem.Detail = &detail
	}

	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(problem.Status)
	if err := json.NewEncoder(w).Encode(problem); err != nil {
		logger.WarnContext(r.Context(), "write problem response", "error", err)
	}
}
