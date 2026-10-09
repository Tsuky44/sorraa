// Package jobs schedules deferred work and runs it from a queue persisted in
// the database, so that every task is idempotent and resumes after a restart
// (NF-03).
package jobs
