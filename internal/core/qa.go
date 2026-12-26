package core

import (
	"context"
	"fmt"
	"strings"
)

// CreateTestcaseInput defines the fields accepted when creating a Testcase.
type CreateTestcaseInput struct {
	SpecKey    *string
	ProjectRef *string
	Title      string
	Mode       TestcaseMode
	Body       *string
	Namespace  *string
	Release    *string
	Metadata   *string
}

// CreateTestsuiteInput defines the fields accepted when creating a Testsuite.
type CreateTestsuiteInput struct {
	SpecKey    *string
	ProjectRef *string
	Title      string
	Body       *string
	Namespace  *string
	Release    *string
	Metadata   *string
}

// UpdateTestcaseInput defines the mutable fields of a Testcase.
type UpdateTestcaseInput struct {
	Key             string
	Title           *string
	Status          *string
	Mode            *TestcaseMode
	Body            *string
	Namespace       *string
	Release         *string
	ExpectedVersion *int
}

// CreateTestrunInput defines the fields accepted when starting a Testrun.
type CreateTestrunInput struct {
	Title     string
	SuiteKey  *string
	SprintKey *string
	Release   *string
	CommitSHA *string
	Executor  *string
	Notes     *string
}

// RecordTestrunResultInput defines a single per-case outcome.
type RecordTestrunResultInput struct {
	RunKey  string
	CaseKey string
	Status  TestResultStatus
	Notes   *string
}

// CreateTestcase registers a reusable QA check linked to its spec/project.
func (a *App) CreateTestcase(ctx context.Context, input CreateTestcaseInput) (*Detail[Testcase], error) {
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, fmt.Errorf("create testcase: empty title: %w", ErrInvalidInput)
	}
	mode := input.Mode
	if mode == "" {
		mode = TestcaseManual
	}
	if !isValidTestcaseMode(mode) {
		return nil, fmt.Errorf("create testcase: invalid mode %q: %w", input.Mode, ErrInvalidInput)
	}

	var detail *Detail[Testcase]
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}

		parents, err := resolveParents(ctx, tx, nil, input.ProjectRef, input.SpecKey)
		if err != nil {
			return err
		}

		object, err := a.insertObject(ctx, tx, objectDraft{
			Type:      TypeTestcase,
			Title:     title,
			Status:    defaultStatus(TypeTestcase),
			Namespace: input.Namespace,
			Release:   input.Release,
			Metadata:  input.Metadata,
		}, actor, now)
		if err != nil {
			return err
		}

		testcase := Testcase{Object: *object, Mode: mode}
		if err := tx.InsertTestcase(ctx, testcase); err != nil {
			return fmt.Errorf("insert testcase %q: %w", object.Key, err)
		}

		var content *Content
		if input.Body != nil {
			content, err = insertContent(ctx, tx, object.ID, 1, ContentMarkdown, *input.Body, actor, now)
			if err != nil {
				return err
			}
		}

		links, err := linkParents(ctx, tx, object.ID, parents, now)
		if err != nil {
			return err
		}

		if err := insertActivity(ctx, tx, &object.ID, actor, "create", nil, nil, nil, optionalOf(object.Key), now); err != nil {
			return err
		}

		detail = &Detail[Testcase]{Item: testcase, Content: content, Links: links}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// GetTestcase returns a Testcase with its current body and links.
func (a *App) GetTestcase(ctx context.Context, key string) (*Detail[Testcase], error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("get testcase: empty key: %w", ErrInvalidInput)
	}

	testcase, err := a.store.GetTestcaseByKey(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get testcase %q: %w", key, err)
	}

	content, links, err := a.objectDetail(ctx, testcase.ID, nil)
	if err != nil {
		return nil, fmt.Errorf("get testcase %q: %w", key, err)
	}
	return &Detail[Testcase]{Item: *testcase, Content: content, Links: links}, nil
}

// ListTestcases lists, sorts and pages testcases.
func (a *App) ListTestcases(ctx context.Context, filter ListFilter) (Page[Testcase], error) {
	if filter.Mode != nil && !isValidTestcaseMode(*filter.Mode) {
		return Page[Testcase]{}, fmt.Errorf("list testcases: invalid mode %q: %w", *filter.Mode, ErrInvalidInput)
	}
	page, err := a.store.ListTestcases(ctx, filter)
	if err != nil {
		return Page[Testcase]{}, fmt.Errorf("list testcases: %w", err)
	}
	return page, nil
}

// UpdateTestcase applies changes to a Testcase with optimistic versioning.
func (a *App) UpdateTestcase(ctx context.Context, input UpdateTestcaseInput) (*Detail[Testcase], error) {
	key := strings.TrimSpace(input.Key)
	if key == "" {
		return nil, fmt.Errorf("update testcase: empty key: %w", ErrInvalidInput)
	}

	var detail *Detail[Testcase]
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}

		current, err := tx.GetObjectByKey(ctx, key)
		if err != nil {
			return fmt.Errorf("resolve testcase %q: %w", key, err)
		}
		if current.Type != TypeTestcase {
			return fmt.Errorf("update testcase %q: object is %q: %w", key, current.Type, ErrNotFound)
		}
		if input.ExpectedVersion != nil && *input.ExpectedVersion != current.Version {
			return fmt.Errorf("update testcase %q: expected version %d, found %d: %w",
				key, *input.ExpectedVersion, current.Version, ErrConflict)
		}

		testcase, err := tx.GetTestcaseByKey(ctx, key)
		if err != nil {
			return fmt.Errorf("load testcase %q: %w", key, err)
		}

		updated := *current
		changes := make([]fieldChange, 0, 6)

		if input.Title != nil {
			title := strings.TrimSpace(*input.Title)
			if title == "" {
				return fmt.Errorf("update testcase %q: empty title: %w", key, ErrInvalidInput)
			}
			if title != updated.Title {
				changes = append(changes, fieldChange{Field: "title", Old: optionalOf(updated.Title), New: optionalOf(title)})
				updated.Title = title
			}
		}

		if input.Status != nil {
			status := strings.TrimSpace(*input.Status)
			if status == "" {
				return fmt.Errorf("update testcase %q: empty status: %w", key, ErrInvalidInput)
			}
			valid, err := tx.IsValidStatus(ctx, TypeTestcase, status)
			if err != nil {
				return fmt.Errorf("validate status %q for %q: %w", status, TypeTestcase, err)
			}
			if !valid {
				statuses, listErr := tx.ListValidStatuses(ctx, TypeTestcase)
				if listErr != nil {
					return fmt.Errorf("list valid statuses for %q: %w", TypeTestcase, listErr)
				}
				return fmt.Errorf("update testcase %q: invalid status %q (valid: %s): %w", key, status, strings.Join(statuses, ", "), ErrInvalidInput)
			}
			if status != updated.Status {
				changes = append(changes, fieldChange{Field: "status", Old: optionalOf(updated.Status), New: optionalOf(status)})
				updated.Status = status
			}
		}

		if err := applyOptionalChange(&updated.Namespace, input.Namespace, "namespace", &changes); err != nil {
			return fmt.Errorf("update testcase %q: %w", key, err)
		}
		if err := applyOptionalChange(&updated.Release, input.Release, "release", &changes); err != nil {
			return fmt.Errorf("update testcase %q: %w", key, err)
		}

		if input.Mode != nil {
			if !isValidTestcaseMode(*input.Mode) {
				return fmt.Errorf("update testcase %q: invalid mode %q: %w", key, *input.Mode, ErrInvalidInput)
			}
			if *input.Mode != testcase.Mode {
				changes = append(changes, fieldChange{
					Field: "mode",
					Old:   optionalOf(string(testcase.Mode)),
					New:   optionalOf(string(*input.Mode)),
				})
				testcase.Mode = *input.Mode
			}
		}

		var newContent *Content
		if input.Body != nil {
			latest, err := detailContent(ctx, tx, current.ID, nil)
			if err != nil {
				return err
			}
			nextVersion := 1
			contentType := ContentMarkdown
			if latest != nil {
				nextVersion = latest.Version + 1
				contentType = latest.ContentType
			}
			if latest == nil || latest.Body != *input.Body {
				newContent, err = insertContent(ctx, tx, current.ID, nextVersion, contentType, *input.Body, actor, now)
				if err != nil {
					return err
				}
				var oldVersion *string
				if latest != nil {
					oldVersion = optionalOf(fmt.Sprintf("%d", latest.Version))
				}
				changes = append(changes, fieldChange{
					Field: "body",
					Old:   oldVersion,
					New:   optionalOf(fmt.Sprintf("%d", newContent.Version)),
				})
			}
		}

		links, err := tx.ListLinks(ctx, current.ID)
		if err != nil {
			return fmt.Errorf("list links for %q: %w", key, err)
		}

		if len(changes) == 0 {
			content, err := detailContent(ctx, tx, current.ID, nil)
			if err != nil {
				return err
			}
			detail = &Detail[Testcase]{Item: *testcase, Content: content, Links: links}
			return nil
		}

		updated.Version = current.Version + 1
		updated.UpdatedAt = now
		if err := tx.UpdateObject(ctx, updated, current.Version); err != nil {
			return fmt.Errorf("update testcase %q: %w", key, err)
		}
		if err := tx.UpdateTestcase(ctx, *testcase); err != nil {
			return fmt.Errorf("update testcase %q: %w", key, err)
		}
		testcase.Object = updated

		for _, change := range changes {
			field := change.Field
			if err := insertActivity(ctx, tx, &current.ID, actor, "update", &field, change.Old, change.New, nil, now); err != nil {
				return err
			}
		}

		content := newContent
		if content == nil {
			content, err = detailContent(ctx, tx, current.ID, nil)
			if err != nil {
				return err
			}
		}
		detail = &Detail[Testcase]{Item: *testcase, Content: content, Links: links}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// CreateTestsuite registers a QA suite linked to its spec/project.
func (a *App) CreateTestsuite(ctx context.Context, input CreateTestsuiteInput) (*Detail[Testsuite], error) {
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, fmt.Errorf("create testsuite: empty title: %w", ErrInvalidInput)
	}

	var detail *Detail[Testsuite]
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}

		parents, err := resolveParents(ctx, tx, nil, input.ProjectRef, input.SpecKey)
		if err != nil {
			return err
		}

		object, err := a.insertObject(ctx, tx, objectDraft{
			Type:      TypeTestsuite,
			Title:     title,
			Status:    defaultStatus(TypeTestsuite),
			Namespace: input.Namespace,
			Release:   input.Release,
			Metadata:  input.Metadata,
		}, actor, now)
		if err != nil {
			return err
		}

		suite := Testsuite{Object: *object}
		if err := tx.InsertTestsuite(ctx, suite); err != nil {
			return fmt.Errorf("insert testsuite %q: %w", object.Key, err)
		}

		var content *Content
		if input.Body != nil {
			content, err = insertContent(ctx, tx, object.ID, 1, ContentMarkdown, *input.Body, actor, now)
			if err != nil {
				return err
			}
		}

		links, err := linkParents(ctx, tx, object.ID, parents, now)
		if err != nil {
			return err
		}

		if err := insertActivity(ctx, tx, &object.ID, actor, "create", nil, nil, nil, optionalOf(object.Key), now); err != nil {
			return err
		}

		detail = &Detail[Testsuite]{Item: suite, Content: content, Links: links}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// GetTestsuite returns a Testsuite with its body, links and ordered cases.
func (a *App) GetTestsuite(ctx context.Context, key string) (*TestsuiteDetail, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("get testsuite: empty key: %w", ErrInvalidInput)
	}

	suite, err := a.store.GetTestsuiteByKey(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get testsuite %q: %w", key, err)
	}

	content, links, err := a.objectDetail(ctx, suite.ID, nil)
	if err != nil {
		return nil, fmt.Errorf("get testsuite %q: %w", key, err)
	}
	cases, err := a.store.ListSuiteCases(ctx, suite.ID)
	if err != nil {
		return nil, fmt.Errorf("get testsuite %q: %w", key, err)
	}

	return &TestsuiteDetail{Item: *suite, Content: content, Links: links, Cases: cases}, nil
}

// ListTestsuites lists, sorts and pages testsuites.
func (a *App) ListTestsuites(ctx context.Context, filter ListFilter) (Page[Testsuite], error) {
	page, err := a.store.ListTestsuites(ctx, filter)
	if err != nil {
		return Page[Testsuite]{}, fmt.Errorf("list testsuites: %w", err)
	}
	return page, nil
}

// AddTestcaseToSuite appends a testcase to the end of a suite.
func (a *App) AddTestcaseToSuite(ctx context.Context, suiteKey string, caseKey string) error {
	suiteKey = strings.TrimSpace(suiteKey)
	caseKey = strings.TrimSpace(caseKey)
	if suiteKey == "" || caseKey == "" {
		return fmt.Errorf("add testcase to suite: empty suite or case key: %w", ErrInvalidInput)
	}

	return a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}

		suite, testcase, err := resolveSuiteAndCase(ctx, tx, suiteKey, caseKey)
		if err != nil {
			return err
		}

		if err := tx.AddSuiteCase(ctx, suite.ID, testcase.ID); err != nil {
			return fmt.Errorf("add testcase %q to suite %q: %w", caseKey, suiteKey, err)
		}

		summary := fmt.Sprintf("%s added to %s", testcase.Key, suite.Key)
		return insertActivity(ctx, tx, &suite.ID, actor, "add_case", nil, nil, nil, &summary, now)
	})
}

// RemoveTestcaseFromSuite removes a testcase from a suite.
func (a *App) RemoveTestcaseFromSuite(ctx context.Context, suiteKey string, caseKey string) error {
	suiteKey = strings.TrimSpace(suiteKey)
	caseKey = strings.TrimSpace(caseKey)
	if suiteKey == "" || caseKey == "" {
		return fmt.Errorf("remove testcase from suite: empty suite or case key: %w", ErrInvalidInput)
	}

	return a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}

		suite, testcase, err := resolveSuiteAndCase(ctx, tx, suiteKey, caseKey)
		if err != nil {
			return err
		}

		if err := tx.RemoveSuiteCase(ctx, suite.ID, testcase.ID); err != nil {
			return fmt.Errorf("remove testcase %q from suite %q: %w", caseKey, suiteKey, err)
		}

		summary := fmt.Sprintf("%s removed from %s", testcase.Key, suite.Key)
		return insertActivity(ctx, tx, &suite.ID, actor, "remove_case", nil, nil, nil, &summary, now)
	})
}

// CreateTestrun starts a running execution for a suite, sprint or release.
func (a *App) CreateTestrun(ctx context.Context, input CreateTestrunInput) (*Testrun, error) {
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, fmt.Errorf("create testrun: empty title: %w", ErrInvalidInput)
	}

	var testrun *Testrun
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}

		suiteOID, err := resolveOptionalObject(ctx, tx, input.SuiteKey, TypeTestsuite, "testsuite")
		if err != nil {
			return err
		}
		sprintOID, err := resolveOptionalObject(ctx, tx, input.SprintKey, TypeSprint, "sprint")
		if err != nil {
			return err
		}

		executor := actor
		if cleaned := cleanOptional(input.Executor); cleaned != nil {
			if err := tx.EnsureUser(ctx, *cleaned, now); err != nil {
				return fmt.Errorf("ensure executor %q: %w", *cleaned, err)
			}
			executor = *cleaned
		}

		prefix, ok := keyPrefix(TypeTestrun)
		if !ok {
			return fmt.Errorf("create testrun: unknown key prefix: %w", ErrInvalidInput)
		}
		sequence, err := tx.NextSequence(ctx, TypeTestrun)
		if err != nil {
			return fmt.Errorf("next sequence for %q: %w", TypeTestrun, err)
		}
		id, err := newID()
		if err != nil {
			return err
		}

		run := Testrun{
			ID:        id,
			Key:       fmt.Sprintf("%s-%03d", prefix, sequence),
			Title:     title,
			SuiteOID:  suiteOID,
			SprintOID: sprintOID,
			Release:   cleanOptional(input.Release),
			CommitSHA: cleanOptional(input.CommitSHA),
			Status:    TestrunRunning,
			Executor:  executor,
			Notes:     cleanOptional(input.Notes),
			CreatedAt: now,
		}
		if err := tx.InsertTestrun(ctx, run); err != nil {
			return fmt.Errorf("insert testrun %q: %w", run.Key, err)
		}
		if err := insertActivity(ctx, tx, nil, actor, "create", nil, nil, nil, optionalOf(run.Key), now); err != nil {
			return err
		}

		testrun = &run
		return nil
	})
	if err != nil {
		return nil, err
	}
	return testrun, nil
}

// GetTestrun returns a run with its per-case results.
func (a *App) GetTestrun(ctx context.Context, key string) (*TestrunDetail, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("get testrun: empty key: %w", ErrInvalidInput)
	}

	run, err := a.store.GetTestrunByKey(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get testrun %q: %w", key, err)
	}
	results, err := a.store.ListTestrunResults(ctx, run.ID)
	if err != nil {
		return nil, fmt.Errorf("get testrun %q: %w", key, err)
	}
	return &TestrunDetail{Item: *run, Results: results}, nil
}

// ListTestruns lists runs filtered by sprint, suite, release or status.
func (a *App) ListTestruns(ctx context.Context, filter TestrunFilter) (Page[Testrun], error) {
	if filter.Status != nil && !isValidTestrunStatus(*filter.Status) {
		return Page[Testrun]{}, fmt.Errorf("list testruns: invalid status %q: %w", *filter.Status, ErrInvalidInput)
	}
	page, err := a.store.ListTestruns(ctx, filter)
	if err != nil {
		return Page[Testrun]{}, fmt.Errorf("list testruns: %w", err)
	}
	return page, nil
}

// RecordTestrunResult upserts the outcome of one testcase inside a run.
func (a *App) RecordTestrunResult(ctx context.Context, input RecordTestrunResultInput) (*TestrunResult, error) {
	runKey := strings.TrimSpace(input.RunKey)
	caseKey := strings.TrimSpace(input.CaseKey)
	if runKey == "" || caseKey == "" {
		return nil, fmt.Errorf("record testrun result: empty run or case key: %w", ErrInvalidInput)
	}
	if !isValidTestResultStatus(input.Status) {
		return nil, fmt.Errorf("record testrun result: invalid status %q: %w", input.Status, ErrInvalidInput)
	}

	var result *TestrunResult
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}

		run, err := tx.GetTestrunByKey(ctx, runKey)
		if err != nil {
			return fmt.Errorf("resolve testrun %q: %w", runKey, err)
		}
		if run.Status != TestrunRunning {
			return fmt.Errorf("record result for testrun %q: run is %q: %w", runKey, run.Status, ErrConflict)
		}

		testcase, err := tx.GetObjectByKey(ctx, caseKey)
		if err != nil {
			return fmt.Errorf("resolve testcase %q: %w", caseKey, err)
		}
		if testcase.Type != TypeTestcase {
			return fmt.Errorf("resolve testcase %q: object is %q: %w", caseKey, testcase.Type, ErrNotFound)
		}

		id, err := newID()
		if err != nil {
			return err
		}
		recorded := TestrunResult{
			ID:        id,
			RunID:     run.ID,
			CaseOID:   testcase.ID,
			CaseKey:   testcase.Key,
			CaseTitle: testcase.Title,
			Status:    input.Status,
			Notes:     cleanOptional(input.Notes),
			CreatedAt: now,
		}
		if err := tx.UpsertTestrunResult(ctx, recorded); err != nil {
			return fmt.Errorf("record result for testrun %q: %w", runKey, err)
		}

		summary := fmt.Sprintf("%s %s %s", run.Key, testcase.Key, input.Status)
		if err := insertActivity(ctx, tx, nil, actor, "result", nil, nil, nil, &summary, now); err != nil {
			return err
		}

		result = &recorded
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// CompleteTestrun closes a run. Unless forced aborted, the final status is
// derived from the recorded results: any failure means failed, otherwise
// passed. A run without results cannot pass.
func (a *App) CompleteTestrun(ctx context.Context, key string, aborted bool) (*TestrunDetail, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("complete testrun: empty key: %w", ErrInvalidInput)
	}

	var detail *TestrunDetail
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}

		run, err := tx.GetTestrunByKey(ctx, key)
		if err != nil {
			return fmt.Errorf("resolve testrun %q: %w", key, err)
		}
		if run.Status != TestrunRunning {
			return fmt.Errorf("complete testrun %q: run is already %q: %w", key, run.Status, ErrConflict)
		}

		results, err := tx.ListTestrunResults(ctx, run.ID)
		if err != nil {
			return fmt.Errorf("list results for testrun %q: %w", key, err)
		}

		var passed, failed, skipped int
		for _, result := range results {
			switch result.Status {
			case TestResultPass:
				passed++
			case TestResultFail:
				failed++
			case TestResultSkip:
				skipped++
			}
		}

		status := TestrunPassed
		switch {
		case aborted:
			status = TestrunAborted
		case failed > 0 || len(results) == 0:
			status = TestrunFailed
		}

		verdict := fmt.Sprintf("%d passed, %d failed, %d skipped", passed, failed, skipped)
		completedAt := now
		run.Status = status
		run.Verdict = &verdict
		run.CompletedAt = &completedAt
		if err := tx.UpdateTestrun(ctx, *run); err != nil {
			return fmt.Errorf("complete testrun %q: %w", key, err)
		}

		summary := fmt.Sprintf("%s %s", run.Key, status)
		if err := insertActivity(ctx, tx, nil, actor, "complete", nil, nil, nil, &summary, now); err != nil {
			return err
		}

		detail = &TestrunDetail{Item: *run, Results: results}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// resolveSuiteAndCase loads a testsuite and a testcase, rejecting type
// mismatches with ErrNotFound.
func resolveSuiteAndCase(ctx context.Context, tx Transaction, suiteKey string, caseKey string) (*Object, *Object, error) {
	suite, err := tx.GetObjectByKey(ctx, suiteKey)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve testsuite %q: %w", suiteKey, err)
	}
	if suite.Type != TypeTestsuite {
		return nil, nil, fmt.Errorf("resolve testsuite %q: object is %q: %w", suiteKey, suite.Type, ErrNotFound)
	}

	testcase, err := tx.GetObjectByKey(ctx, caseKey)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve testcase %q: %w", caseKey, err)
	}
	if testcase.Type != TypeTestcase {
		return nil, nil, fmt.Errorf("resolve testcase %q: object is %q: %w", caseKey, testcase.Type, ErrNotFound)
	}
	return suite, testcase, nil
}

// resolveOptionalObject resolves an optional key into its object ID, checking
// the expected type.
func resolveOptionalObject(ctx context.Context, tx Transaction, key *string, want ObjectType, label string) (*string, error) {
	cleaned := cleanOptional(key)
	if cleaned == nil {
		return nil, nil
	}
	object, err := tx.GetObjectByKey(ctx, *cleaned)
	if err != nil {
		return nil, fmt.Errorf("resolve %s %q: %w", label, *cleaned, err)
	}
	if object.Type != want {
		return nil, fmt.Errorf("resolve %s %q: object is %q: %w", label, *cleaned, object.Type, ErrNotFound)
	}
	id := object.ID
	return &id, nil
}
