package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// HealthIssues returns the problems the last check left standing.
func (s *Store) HealthIssues(ctx context.Context) ([]core.HealthIssue, error) {
	rows, err := s.reader().ListHealthIssues(ctx)
	if err != nil {
		return nil, fmt.Errorf("select health issues: %w", err)
	}

	issues := make([]core.HealthIssue, 0, len(rows))
	for _, row := range rows {
		issues = append(issues, core.HealthIssue{
			Code:     core.HealthCode(row.Code),
			Severity: core.HealthSeverity(row.Severity),
			Subject:  core.HealthSubject{Kind: row.SubjectKind, ID: row.SubjectID, Name: row.SubjectName},
			Detail:   row.Detail,
			Since:    time.Unix(row.Since, 0).UTC(),
		})
	}

	return issues, nil
}

// ReplaceHealthIssues makes the stored problems exactly issues: the new ones
// are added, those that last keep their first sighting, the others go.
func (s *Store) ReplaceHealthIssues(ctx context.Context, issues []core.HealthIssue) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)

		stored, err := q.ListHealthIssues(ctx)
		if err != nil {
			return fmt.Errorf("select health issues: %w", err)
		}
		kept := make(map[string]bool, len(issues))
		for _, issue := range issues {
			kept[issue.Key()] = true
			err := q.UpsertHealthIssue(ctx, sqlcgen.UpsertHealthIssueParams{
				Key:         issue.Key(),
				Code:        string(issue.Code),
				Severity:    string(issue.Severity),
				SubjectKind: issue.Subject.Kind,
				SubjectID:   issue.Subject.ID,
				SubjectName: issue.Subject.Name,
				Detail:      issue.Detail,
				Since:       issue.Since.Unix(),
			})
			if err != nil {
				return fmt.Errorf("upsert health issue %s: %w", issue.Key(), err)
			}
		}
		for _, row := range stored {
			if kept[row.Key] {
				continue
			}
			if err := q.DeleteHealthIssue(ctx, row.Key); err != nil {
				return fmt.Errorf("delete health issue %s: %w", row.Key, err)
			}
		}

		return nil
	})
}

// MediaFilePaths returns at most limit paths of the files the library holds
// under a root folder, by file, after the file given (0 for the first page),
// with the identifier of the last one.
func (s *Store) MediaFilePaths(ctx context.Context, rootFolderID, afterID int64, limit int) ([]string, int64, error) {
	rows, err := s.reader().ListMediaFilesOfRootFolder(ctx, sqlcgen.ListMediaFilesOfRootFolderParams{
		RootFolderID: rootFolderID, AfterID: afterID, PageSize: int64(limit),
	})
	if err != nil {
		return nil, 0, fmt.Errorf("select files of root folder %d: %w", rootFolderID, err)
	}

	paths := make([]string, 0, len(rows))
	last := afterID
	for _, row := range rows {
		paths = append(paths, row.Path)
		last = row.ID
	}

	return paths, last, nil
}
