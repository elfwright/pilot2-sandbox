from temporalio.common import WorkflowIDReusePolicy
from temporalio.exceptions import WorkflowAlreadyStartedError

from orchestrator.poller import poll_once


class FakeClient:
    def __init__(self, already_started=()):
        self.already_started = set(already_started)
        self.calls = []

    async def start_workflow(self, workflow, arg, *, id, task_queue, id_reuse_policy):
        self.calls.append((arg, id, task_queue, id_reuse_policy))
        if id in self.already_started:
            raise WorkflowAlreadyStartedError(id, "TagCreativeWorkflow")
        self.already_started.add(id)


async def test_starts_one_workflow_per_pending_creative_once():
    client = FakeClient(already_started={"tag-b"})

    async def pending():
        return ["a", "b"]

    assert await poll_once(client, pending, "q") == ["a"]
    assert client.calls == [
        ("a", "tag-a", "q", WorkflowIDReusePolicy.REJECT_DUPLICATE),
        ("b", "tag-b", "q", WorkflowIDReusePolicy.REJECT_DUPLICATE),
    ]
    # The next round finds "a" still pending (its workflow may have closed) and starts nothing.
    assert await poll_once(client, pending, "q") == []
