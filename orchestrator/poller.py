"""The poller: every 2 s, start TagCreativeWorkflow for each pending creative.

Each workflow's id is `tag-<creative id>`, started with REJECT_DUPLICATE, so a creative is
tagged once even after its workflow has closed. Run from the repository root:
python -m orchestrator.poller
"""

from __future__ import annotations

import asyncio
from collections.abc import Awaitable, Callable

from temporalio.client import Client
from temporalio.common import WorkflowIDReusePolicy
from temporalio.exceptions import WorkflowAlreadyStartedError

from orchestrator import db
from orchestrator.runtime import connect, log, setup_logging, stop_event, task_queue
from orchestrator.workflows import TagCreativeWorkflow

POLL_INTERVAL_SECONDS = 2.0


def workflow_id(creative_id: str) -> str:
    return f"tag-{creative_id}"


async def poll_once(
    client: Client, fetch_pending: Callable[[], Awaitable[list[str]]], queue: str
) -> list[str]:
    """Start a workflow for every pending creative not started before; return those started."""
    started = []
    for creative_id in await fetch_pending():
        try:
            await client.start_workflow(
                TagCreativeWorkflow.run,
                creative_id,
                id=workflow_id(creative_id),
                task_queue=queue,
                id_reuse_policy=WorkflowIDReusePolicy.REJECT_DUPLICATE,
            )
        except WorkflowAlreadyStartedError:
            continue
        log.info("started %s", workflow_id(creative_id))
        started.append(creative_id)
    return started


async def main() -> None:
    setup_logging()
    stop = stop_event()
    await db.check_owner_role()
    client = await connect()
    log.info("poller started, every %.0f s", POLL_INTERVAL_SECONDS)
    while not stop.is_set():
        try:
            await poll_once(client, db.pending_ids, task_queue())
        except Exception as e:  # noqa: BLE001 - one failed round must not stop the poller
            log.warning("poll failed: %s: %s", type(e).__name__, e)
        try:
            await asyncio.wait_for(stop.wait(), POLL_INTERVAL_SECONDS)
        except TimeoutError:
            pass
    log.info("poller stopped")


if __name__ == "__main__":
    asyncio.run(main())
