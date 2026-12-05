import pytest
from temporalio.exceptions import (
    ActivityError,
    ApplicationError,
    RetryState,
    TimeoutError,
)
from temporalio.testing import ActivityEnvironment

from orchestrator.activities import TagActivities
from orchestrator.db import CreativeRow
from orchestrator.tagger import FAIL_TAGGING_USER_REQUEST_ERROR, client_for
from orchestrator.tests.fakes import DownTagger, FakeDB
from orchestrator.workflows import MAX_ATTEMPTS, failure_message

TEST_ID = "00000000-0000-4000-8000-000000000001"
MAGIC_ID = "00000000-0000-4000-8000-000000000002"
REAL_ID = "00000000-0000-4000-8000-000000000003"
DONE_ID = "00000000-0000-4000-8000-000000000004"


def make(db: FakeDB) -> TagActivities:
    def pick(is_test_user):
        return client_for(True, "") if is_test_user else DownTagger()

    return TagActivities(load=db.load, save=db.save, client_for=pick)


def fake_db() -> FakeDB:
    return FakeDB(
        CreativeRow(TEST_ID, "Spring launch banner", "pending", True),
        CreativeRow(MAGIC_ID, FAIL_TAGGING_USER_REQUEST_ERROR, "pending", True),
        CreativeRow(REAL_ID, "Spring launch banner", "pending", False),
        CreativeRow(DONE_ID, "Already tagged", "tagged", True),
    )


async def test_test_user_creative_is_tagged_by_the_mock():
    db = fake_db()
    assert await ActivityEnvironment().run(make(db).tag_creative, TEST_ID) == "tagged"
    assert db.saved == [(TEST_ID, "tagged", "display-banner", None)]


async def test_magic_name_is_refused_without_retry():
    db = fake_db()
    with pytest.raises(
        ApplicationError, match="mock tagger: user request error"
    ) as excinfo:
        await ActivityEnvironment().run(make(db).tag_creative, MAGIC_ID)
    assert excinfo.value.non_retryable
    assert db.saved == []  # the workflow records the failure through mark_failed


async def test_transient_error_is_left_to_temporal_retries():
    db = fake_db()
    with pytest.raises(ConnectionError):
        await ActivityEnvironment().run(make(db).tag_creative, REAL_ID)
    assert db.saved == []


async def test_a_settled_creative_is_left_alone():
    db = fake_db()
    assert await ActivityEnvironment().run(make(db).tag_creative, DONE_ID) == "tagged"
    assert db.saved == []


async def test_a_missing_creative_is_not_retried():
    db = fake_db()
    with pytest.raises(ApplicationError) as excinfo:
        await ActivityEnvironment().run(
            make(db).tag_creative, "00000000-0000-4000-8000-0000000000ff"
        )
    assert excinfo.value.non_retryable


async def test_mark_failed_records_the_error_through_the_same_write():
    db = fake_db()
    await ActivityEnvironment().run(
        make(db).mark_failed, REAL_ID, "tagging failed: boom"
    )
    assert db.saved == [(REAL_ID, "failed", None, "tagging failed: boom")]
    assert db.rows[REAL_ID].status == "failed"


def activity_error(retry_state, cause):
    err = ActivityError(
        "activity error",
        scheduled_event_id=1,
        started_event_id=2,
        identity="test",
        activity_type="tag_creative",
        activity_id="1",
        retry_state=retry_state,
    )
    err.__cause__ = cause
    return err


@pytest.mark.parametrize(
    ("retry_state", "cause", "want"),
    [
        (
            RetryState.NON_RETRYABLE_FAILURE,
            ApplicationError("mock tagger: user request error"),
            "mock tagger: user request error",
        ),
        (
            RetryState.MAXIMUM_ATTEMPTS_REACHED,
            ApplicationError("tagging service unreachable"),
            f"tagging failed after {MAX_ATTEMPTS} attempts: tagging service unreachable",
        ),
        (
            RetryState.TIMEOUT,
            TimeoutError(
                "activity StartToClose timeout", type=None, last_heartbeat_details=[]
            ),
            "tagging failed: activity StartToClose timeout",
        ),
    ],
)
def test_failure_message(retry_state, cause, want):
    assert failure_message(activity_error(retry_state, cause)) == want
