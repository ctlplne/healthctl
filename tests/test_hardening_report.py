import unittest

from collections import Counter
from subprocess import CompletedProcess

from unittest.mock import patch

from scripts import check_hardening as checks
from scripts.check_hardening import postgres_detail, verification_detail


class VerificationDetail(unittest.TestCase):
    def test_build_failure_after_passing_go_output(self):
        output = "\n".join("source_test.go:37: diagnostic " + str(i) for i in range(200))
        message = "Error: Unsupported notice link: docs/v1/transfer.md"
        result = verification_detail(output, "#42 " + message + "\nfailed to solve: build failed")
        self.assertIn(message, result.splitlines()[0])
        self.assertIn("failed to solve:", result)

    def test_nested_browser_and_go_errors_survive_cleanup(self):
        result = verification_detail("--- FAIL: TestA\n  ✘ attempt 1\n  1 failed", "Removed\n"*60)
        self.assertIn("--- FAIL: TestA", result)
        self.assertIn("✘ attempt", result)
        self.assertIn("1 failed", result)

    def test_focused_speech_counts_are_kept_without_log_text(self):
        counts = "Focused Sign in log lines 422 focus events 13 speech events 0"
        diagnostic = ('Reader counters {"button":3,"named":2,"keyboard":0,"changed":0,"queued":0,'
                      '"ignored":2,"suppressed":1,"focusMode":4,"browseMode":0,"inactive":0,'
                      '"loading":0,"exception":0}')
        failure = "AssertionError [ERR_ASSERTION]: Missing focused speech event: Sign in"
        result = verification_detail(
            "fixture.go:15: passing event\n" * 120 + "  100 passed (15.8m)\n",
            "Reader keyboard desktop\nExpected control offset -17\n" +
            "Expected control offset 0 raw sample\n" + counts + "\n" + diagnostic + "\n" +
            'Reader counters {"button":"raw sample"}\n' +
            "Focused Sign in log lines 0 focus events 0 speech events 0 raw sample\n"
            "Focused unknown control log lines 8 focus events 3 speech events 2\n" +
            failure + "\n" + "Removed\n" * 90)
        self.assertIn("Reader keyboard desktop", result)
        self.assertIn("Expected control offset -17", result)
        self.assertIn(counts, result)
        self.assertIn(diagnostic, result)
        self.assertIn(failure, result)
        self.assertNotIn("raw sample", result)
        self.assertNotIn("unknown control", result)

    def test_browser_evidence_location_and_timeout(self):
        result = verification_detail("  ✘ download\n    TimeoutError: page.waitForEvent: waiting for download\n    Error Context: test-results/one/error-context.md\n  1 failed", "")
        self.assertIn("TimeoutError: page.waitForEvent", result)
        self.assertIn("test-results/one/error-context.md", result)

    def test_browser_parse_error(self):
        result = verification_detail("SyntaxError: failed to collect tests\nError: No tests found", "Removed\n"*60)
        self.assertIn("SyntaxError: failed to collect tests", result)
        self.assertIn("No tests found", result)

    def test_package_timeout_before_long_stack(self):
        output = "panic: test timed out after 10m0s\nrunning tests:\n    TestExample (1m0s)\n\n" + (
            "stack.go:234: stack\n" * 200) + "FAIL\tpackage 600.1s"
        result = verification_detail(output, "")
        self.assertIn("panic: test timed out", result)
        self.assertIn("TestExample (1m0s)", result)
        self.assertIn("package 600.1s", result)

    def test_unrecognized_tool_error_retained(self):
        result = verification_detail("passed_test.go:17: observation", "unexpected exit from a dependency")
        self.assertIn("unexpected exit", result)


class DatabaseCoverage(unittest.TestCase):
    names = ["TestOnePostgres", "TestTwoPostgres", "TestObservationPhotoLifecycle"]

    def result(self, names, extra="", code=0):
        passed = "".join(f"--- PASS: {name} (0.01s)\n" for name in names)
        return postgres_detail(Counter(self.names), CompletedProcess([], code, passed + extra, ""))

    def test_missing_repeated_and_skipped_do_not_pass(self):
        self.assertTrue(self.result(self.names)[0])
        for incomplete in [self.names[:2], self.names[1:], self.names[1:] + self.names[1:2], self.names + self.names[:1]]:
            self.assertFalse(self.result(incomplete)[0])
        self.assertFalse(self.result(self.names, "--- SKIP: TestOtherPostgres (0.00s)")[0])
        self.assertFalse(self.result(self.names, code=1)[0])

    def test_deadline_keeps_each_missing_name_and_the_running_case(self):
        ok, message = self.result(self.names[2:], "panic: test timed out after 29m0s\nrunning tests:\n    TestOnePostgres (5m0s)\n\n", 1)
        self.assertFalse(ok)
        self.assertIn("TestOnePostgres (5m0s)", message)
        self.assertIn("TestTwoPostgres", message)


class SafetyCoverage(unittest.TestCase):
    def result(self, name, body, code=0):
        return CompletedProcess([], code, f"=== RUN   {name}\n{body}\n--- PASS: {name} (0.01s)\nPASS\n", "")

    def test_incomplete_outputs_do_not_pass(self):
        line = "HOLDOUT rows=40 urgent_missed=0/28 false_alarms=0/12"
        out = self.result("TestCorpusHoldout", line)
        self.assertTrue(checks.holdout_detail(out.stdout)[0])
        for log in ("", "PASS\n", line, out.stdout + out.stdout,
                    out.stdout.replace("PASS:", "SKIP:"), out.stdout.replace("=== RUN", "=== OMIT"),
                    out.stdout.replace(line, line + "\n" + line), out.stdout.replace("40", "39"),
                    out.stdout.replace("0/28", "0/0"), out.stdout.replace("0/12", "0/11"),
                    out.stdout.replace("0/28", "29/28"), out.stdout.replace("0/12", "13/12")):
            with self.subTest(log=log):
                self.assertFalse(checks.holdout_detail(log)[0])
        out.returncode = 1
        with patch.object(checks, "go_run_test", return_value=out):
            self.assertFalse(checks.holdout()[0])

    def test_discrepancies_stop_the_run(self):
        for counts in ("urgent_missed=12/28 false_alarms=0/12", "urgent_missed=0/28 false_alarms=1/12"):
            out = self.result("TestCorpusHoldout", "HOLDOUT rows=40 " + counts)
            with patch.object(checks, "go_run_test", return_value=out):
                ok, detail = checks.holdout()
            self.assertFalse(ok)
            self.assertIn("docs/v1/safety.md", detail)

    def test_all_input_paths_and_draft_must_run(self):
        def result(paths, draft="TestDraftResponseScreens"):
            name = "TestEveryInputPathScreens"
            body = "\n".join(f"=== RUN   {name}/{p}\n    --- PASS: {name}/{p} (0.01s)" for p in paths)
            with patch.object(checks, "go_run_test", side_effect=[self.result(name, body), self.result(draft, "")]):
                return checks.every_input_path()[0]

        paths = sorted(checks.WARNING_PATHS)
        self.assertGreaterEqual(len(paths), 15)
        self.assertTrue(result(paths))
        self.assertFalse(result(paths, "TestOther"))
        self.assertFalse(result(paths + paths[:1]))
        self.assertFalse(result(paths[1:] + ["unrelated"]))

    def test_reduced_invariant_coverage_does_not_pass(self):
        for sequences, steps, ok in ((1500, 37500, True), (1499, 37500, False), (1500, 37499, False)):
            out = self.result("TestRandomActionInvariants", f"PROPERTY sequences={sequences} checked_steps={steps}")
            with patch.object(checks, "go_run_test", return_value=out):
                self.assertEqual(checks.property_test()[0], ok)
