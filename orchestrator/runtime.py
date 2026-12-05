"""What the worker and the poller share: settings, logging, the Temporal connection and a
stop signal."""

from __future__ import annotations

import asyncio
import logging
import os
import signal

from temporalio.client import Client

from orchestrator.workflows import DEFAULT_TASK_QUEUE

log = logging.getLogger("orchestrator")


def task_queue() -> str:
    return os.environ.get("TASK_QUEUE", DEFAULT_TASK_QUEUE)


def setup_logging() -> None:
    logging.basicConfig(
        level=logging.INFO, format="%(asctime)s %(levelname)s %(name)s %(message)s"
    )


async def connect(attempts: int = 30) -> Client:
    """Connect to TEMPORAL_SERVER_ADDRESS, waiting up to about a minute for it to come up."""
    address = os.environ.get("TEMPORAL_SERVER_ADDRESS", "127.0.0.1:7233")
    for attempt in range(1, attempts + 1):
        try:
            return await Client.connect(address, namespace="default")
        except Exception as e:  # the server is not up yet
            if attempt == attempts:
                raise
            log.info("Temporal at %s not ready (%s), retrying", address, e)
            await asyncio.sleep(2)
    raise AssertionError("unreachable")


def stop_event() -> asyncio.Event:
    """An event set on SIGTERM or SIGINT, so both processes stop cleanly."""
    stop = asyncio.Event()
    loop = asyncio.get_running_loop()
    for sig in (signal.SIGTERM, signal.SIGINT):
        loop.add_signal_handler(sig, stop.set)
    return stop
