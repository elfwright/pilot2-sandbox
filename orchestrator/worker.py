"""The Temporal worker: TagCreativeWorkflow and its activities, tag_creative and mark_failed.

Run from the repository root: python -m orchestrator.worker
"""

from __future__ import annotations

import asyncio
import os

from temporalio.worker import Worker

from orchestrator import db
from orchestrator.activities import TagActivities
from orchestrator.runtime import connect, log, setup_logging, stop_event, task_queue
from orchestrator.tagger import client_for
from orchestrator.workflows import TagCreativeWorkflow


async def main() -> None:
    setup_logging()
    stop = stop_event()
    await db.check_owner_role()
    client = await connect()
    tagger_url = os.environ.get("TAGGER_URL", "")
    activities = TagActivities(
        load=db.load_creative,
        save=db.save_result,
        client_for=lambda is_test_user: client_for(is_test_user, tagger_url),
    )
    worker = Worker(
        client,
        task_queue=task_queue(),
        workflows=[TagCreativeWorkflow],
        activities=activities.activities(),
    )
    async with worker:
        log.info("worker polling task queue %s", task_queue())
        await stop.wait()
    log.info("worker stopped")


if __name__ == "__main__":
    asyncio.run(main())
