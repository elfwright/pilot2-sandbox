"""Stand-ins for the database the activities are handed."""

import dataclasses

from orchestrator.db import CreativeRow


class FakeDB:
    """Keeps creatives in memory; like the real write, it changes only a pending row."""

    def __init__(self, *rows: CreativeRow, fail_loads: bool = False):
        self.rows = {r.id: r for r in rows}
        self.saved = []
        self.fail_loads = fail_loads

    async def load(self, creative_id):
        if self.fail_loads:
            raise ConnectionError("database unreachable")
        return self.rows.get(creative_id)

    async def save(self, creative_id, *, status, tag=None, error=None):
        row = self.rows.get(creative_id)
        if row is not None and row.status == "pending":
            self.rows[creative_id] = dataclasses.replace(row, status=status)
            self.saved.append((creative_id, status, tag, error))


class DownTagger:
    """A tagging service that is unreachable."""

    async def tag(self, request):
        raise ConnectionError("tagging service unreachable")
