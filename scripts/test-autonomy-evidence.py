"""Regression cases for autonomy evidence schemas and the workflow map (requires jsonschema)."""
import copy
import json
from pathlib import Path
import unittest

from jsonschema import Draft202012Validator, FormatChecker

REPO = Path(__file__).resolve().parent.parent


def load(path):
    return json.loads((REPO / path).read_text(encoding="utf-8"))


def schema_choices(field):
    if "enum" in field:
        return field["enum"]
    # The SDK-generated brief and runtime schemas document these choices as strings.
    description = field["description"].removeprefix("One of ")
    return description.replace(", or ", ", ").replace(" or ", ", ").split(", ")


class EvidenceSchemaTests(unittest.TestCase):
    def setUp(self):
        self.audit = self.validator("audit-event")
        self.qa = self.validator("qa-run")
        self.audit_example = load("scripts/testdata/autonomy/audit-event.example.json")
        self.qa_example = load("scripts/testdata/autonomy/qa-run.example.json")

    def validator(self, name):
        schema = load(f"docs/autonomy/schemas/{name}.schema.json")
        Draft202012Validator.check_schema(schema)
        return Draft202012Validator(schema, format_checker=FormatChecker())

    def test_examples(self):
        self.audit.validate(self.audit_example)
        self.qa.validate(self.qa_example)

    def test_optional_calculation_basis_binding(self):
        case = copy.deepcopy(self.qa_example)
        case["calculation_basis_sha256"] = "a" * 64
        self.assertTrue(self.qa.is_valid(case))
        case["calculation_basis_sha256"] = "not-a-digest"
        self.assertFalse(self.qa.is_valid(case))

    def test_live_pid_and_unknown_outcome(self):
        case = copy.deepcopy(self.audit_example)
        del case["runtime"]["pid"]
        self.assertFalse(self.audit.is_valid(case))
        case["execution_context"] = "go"
        case["outcome"] = "unknown"
        self.assertFalse(self.audit.is_valid(case))
        case["notes"] = ["Timed out. Inspect state before retry."]
        self.assertTrue(self.audit.is_valid(case))

    def test_decisive_check_needs_hashed_evidence(self):
        case = copy.deepcopy(self.qa_example)
        case["checks"][0]["evidence"][0]["sha256"] = "invalid"
        self.assertFalse(self.qa.is_valid(case))
        case["checks"][0]["evidence"] = []
        self.assertFalse(self.qa.is_valid(case))

    def test_overall_result_must_match_checks(self):
        case = copy.deepcopy(self.qa_example)
        case["overall"] = "pass"
        self.assertFalse(self.qa.is_valid(case))
        case["checks"][1]["status"] = "not_applicable"
        self.assertTrue(self.qa.is_valid(case))
        case["checks"][0]["status"] = "fail"
        self.assertFalse(self.qa.is_valid(case))
        case["overall"] = "fail"
        self.assertTrue(self.qa.is_valid(case))

    def test_inconclusive_run_requires_limitations(self):
        case = copy.deepcopy(self.qa_example)
        case["limitations"] = []
        self.assertFalse(self.qa.is_valid(case))


class WorkflowMapTests(unittest.TestCase):
    def setUp(self):
        self.workflow = load("docs/autonomy/workflows.json")
        self.brief = load(self.workflow["brief_schema"])
        self.contract = load(self.workflow["contract_baseline"])

    def test_stages_match_brief_and_audit(self):
        stages = self.workflow["stages"]
        ids = [stage["id"] for stage in stages]
        self.assertEqual(ids, schema_choices(self.brief["properties"]["target_stage"]))
        audit = load("docs/autonomy/schemas/audit-event.schema.json")
        self.assertEqual(ids, audit["properties"]["stage"]["enum"])
        self.assertEqual(len(ids), len(set(ids)))
        approvals = self.brief["properties"]["approvals"]["items"]["properties"]["action"]
        self.assertEqual([stage["approval_action"] for stage in stages if stage["approval_action"]],
                         schema_choices(approvals))
        for index, stage in enumerate(stages):
            with self.subTest(stage=stage["id"]):
                self.assertTrue(set(stage["requires_stages"]) <= set(ids[:index]))
                self.assertTrue(set(stage.get("reuses_stage_routes", [])) <= set(stage["requires_stages"]))
                self.assertTrue(stage["exit_evidence"])
                self.assertTrue(stage["reuse_when"])
        self.assertNotIn("optimize", stages[-1]["requires_stages"])

    def test_tool_routes_match_reviewed_contract(self):
        tools = {tool["name"]: tool for tool in self.contract["tools"]}
        self.assertIn(self.workflow["brief_validator"], tools)
        for stage in self.workflow["stages"]:
            for route in stage["routes"]:
                with self.subTest(stage=stage["id"], route=route):
                    self.assertIn(route["tool"], tools)
                    self.assertIn(route["access"], self.workflow["tool_access"])
                    tool = tools[route["tool"]]
                    if route["access"] == "read":
                        self.assertTrue(tool["annotations"]["readOnlyHint"])
                    if "operations" in route:
                        operations = schema_choices(tool["inputSchema"]["properties"]["operation"])
                        self.assertTrue(set(route["operations"]) <= set(operations))


if __name__ == "__main__":
    unittest.main()
