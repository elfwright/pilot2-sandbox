"""The workflow's activities: tag_creative, the one tagging call, and mark_failed."""

from __future__ import annotations

from collections.abc import Awaitable, Callable
from typing import Protocol

from temporalio import activity
from temporalio.exceptions import ApplicationError

from orchestrator.db import CreativeRow
from orchestrator.models.tag_request import TagRequest
from orchestrator.tagger import TaggerClient, TaggingRejected

LoadCreative = Callable[[str], Awaitable[CreativeRow | None]]


class SaveResult(Protocol):
    def __call__(
        self,
        creative_id: str,
        *,
        status: str,
        tag: str | None = None,
        error: str | None = None,
    ) -> Awaitable[None]: ...


class TagActivities:
    """Holds what the activities are handed, so a test passes fakes for the database."""

    def __init__(
        self,
        load: LoadCreative,
        save: SaveResult,
        client_for: Callable[[bool], TaggerClient],
    ) -> None:
        self._load = load
        self._save = save
        self._client_for = client_for

    @activity.defn(name="tag_creative")
    async def tag_creative(self, creative_id: str) -> str:
        """Tag a pending creative and record the tag. A failure raises: a refused request at
        once, any other error after Temporal's retries; the workflow then runs mark_failed."""
        row = await self._load(creative_id)
        if row is None:
            raise ApplicationError(
                f"creative {creative_id} not found", non_retryable=True
            )
        if row.status != "pending":
            return row.status
        try:
            client = self._client_for(row.is_test_user)
            result = await client.tag(TagRequest(creative_id=row.id, name=row.name))
        except TaggingRejected as e:
            raise ApplicationError(
                str(e), type="TaggingRejected", non_retryable=True
            ) from e
        await self._save(creative_id, status="tagged", tag=result.tag)
        return "tagged"

    @activity.defn(name="mark_failed")
    async def mark_failed(self, creative_id: str, error: str) -> None:
        """Record that tagging gave up, through the same write as a tag."""
        await self._save(creative_id, status="failed", error=error)

    def activities(self) -> list[Callable[..., Awaitable[object]]]:
        """Every activity the workflow runs, for a worker to register."""
        return [self.tag_creative, self.mark_failed]
