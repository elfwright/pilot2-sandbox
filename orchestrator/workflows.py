"""TagCreativeWorkflow: tag one creative, and record a failure when tagging gives up.

Kept apart from the activities' module because Temporal replays workflow code in a sandbox
that must not import the database driver.
"""

from __future__ import annotations

from datetime import timedelta

from temporalio import workflow
from temporalio.common import RetryPolicy
from temporalio.exceptions import ActivityError, RetryState

DEFAULT_TASK_QUEUE = "sandbox-task-queue"

# tag_creative's attempts, the first included.
MAX_ATTEMPTS = 3
TAG_TIMEOUT = timedelta(seconds=30)


def failure_message(err: ActivityError) -> str:
    """The error recorded on a creative whose tagging gave up."""
    cause = err.cause
    detail = getattr(cause, "message", None) or str(cause or err)
    if err.retry_state == RetryState.NON_RETRYABLE_FAILURE:
        return detail
    if err.retry_state == RetryState.MAXIMUM_ATTEMPTS_REACHED:
        return f"tagging failed after {MAX_ATTEMPTS} attempts: {detail}"
    return f"tagging failed: {detail}"


@workflow.defn
class TagCreativeWorkflow:
    @workflow.run
    async def run(self, creative_id: str) -> str:
        """Returns the creative's final status, `tagged` or `failed`."""
        try:
            return await workflow.execute_activity(
                "tag_creative",
                creative_id,
                result_type=str,
                start_to_close_timeout=TAG_TIMEOUT,
                retry_policy=RetryPolicy(
                    maximum_attempts=MAX_ATTEMPTS,
                    initial_interval=timedelta(seconds=1),
                    backoff_coefficient=2.0,
                ),
            )
        except ActivityError as e:
            # Whatever ended tagging (a refused request, the last attempt failing or timing out,
            # a worker lost mid-attempt, the database), the creative must not stay pending: the
            # poller never starts its workflow again.
            error = failure_message(e)
        workflow.logger.warning("tagging %s failed: %s", creative_id, error)
        await workflow.execute_activity(
            "mark_failed",
            args=[creative_id, error],
            start_to_close_timeout=timedelta(seconds=10),
            # No attempt limit: it retries until the database takes the write.
            retry_policy=RetryPolicy(
                initial_interval=timedelta(seconds=1),
                maximum_interval=timedelta(seconds=30),
            ),
        )
        return "failed"
