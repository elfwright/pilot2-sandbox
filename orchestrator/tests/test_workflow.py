"""The workflow end to end on a local Temporal dev server.

Runs only where the `temporal` CLI is on the path: the test never downloads a server.
"""

import asyncio
import shutil
import uuid

import pytest
from temporalio.testing import WorkflowEnvironment
from temporalio.worker import Worker

from orchestrator.activities import TagActivities
from orchestrator.db import CreativeRow
from orchestrator.tagger import FAIL_TAGGING_USER_REQUEST_ERROR, client_for
from orchestrator.tests.fakes import DownTagger, FakeDB
from orchestrator.workflows import MAX_ATTEMPTS, TagCreativeWorkflow

TEMPORAL = shutil.which("temporal")

pytestmark = pytest.mark.skipif(TEMPORAL is None, reason="no temporal CLI on PATH")

TEST_ID = "00000000-0000-4000-8000-000000000001"
MAGIC_ID = "00000000-0000-4000-8000-000000000002"
REAL_ID = "00000000-0000-4000-8000-000000000003"


def pick(is_test_user):
    return client_for(True, "") if is_test_user else DownTagger()


async def run_all(env, activities, ids):
    queue = f"test-{uuid.uuid4()}"
    async with Worker(
        env.client,
        task_queue=queue,
        workflows=[TagCreativeWorkflow],
        activities=activities.activities(),
    ):
        return await asyncio.gather(
            *(
                env.client.execute_workflow(
                    TagCreativeWorkflow.run, i, id=f"tag-{i}-{queue}", task_queue=queue
                )
                for i in ids
            )
        )


async def test_workflow_tags_and_records_every_failure():
    db = FakeDB(
        CreativeRow(TEST_ID, "Spring launch banner", "pending", True),
        CreativeRow(MAGIC_ID, FAIL_TAGGING_USER_REQUEST_ERROR, "pending", True),
        CreativeRow(REAL_ID, "Spring launch banner", "pending", False),
    )
    activities = TagActivities(load=db.load, save=db.save, client_for=pick)
    async with await WorkflowEnvironment.start_local(
        dev_server_existing_path=TEMPORAL
    ) as env:
        results = await run_all(env, activities, [TEST_ID, MAGIC_ID, REAL_ID])
    assert results == ["tagged", "failed", "failed"]
    saved = {s[0]: s[1:] for s in db.saved}
    assert saved[TEST_ID] == ("tagged", "display-banner", None)
    assert saved[MAGIC_ID] == ("failed", None, "mock tagger: user request error")
    status, tag, error = saved[REAL_ID]
    assert (status, tag) == ("failed", None)
    assert error == (
        f"tagging failed after {MAX_ATTEMPTS} attempts: tagging service unreachable"
    )


async def test_a_creative_whose_load_keeps_failing_still_ends_failed():
    """tag_creative cannot even read the row; mark_failed's write still lands."""
    db = FakeDB(
        CreativeRow(TEST_ID, "Spring launch banner", "pending", True), fail_loads=True
    )
    activities = TagActivities(load=db.load, save=db.save, client_for=pick)
    async with await WorkflowEnvironment.start_local(
        dev_server_existing_path=TEMPORAL
    ) as env:
        assert await run_all(env, activities, [TEST_ID]) == ["failed"]
    assert db.saved == [
        (
            TEST_ID,
            "failed",
            None,
            f"tagging failed after {MAX_ATTEMPTS} attempts: database unreachable",
        )
    ]
