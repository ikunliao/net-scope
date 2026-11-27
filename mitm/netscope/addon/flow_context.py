"""Stable NetScope identity for each mitmproxy HTTPFlow."""

from dataclasses import dataclass
from typing import Dict, Optional

from netscope.flow.id import uuid7


@dataclass(frozen=True)
class FlowContext:
    flow_id: str


class FlowContextStore:
    def __init__(self) -> None:
        self._contexts: Dict[str, FlowContext] = {}

    def get_or_create(self, mitm_flow_id: str) -> FlowContext:
        context = self._contexts.get(mitm_flow_id)
        if context is None:
            context = FlowContext(flow_id=uuid7())
            self._contexts[mitm_flow_id] = context
        return context

    def pop(self, mitm_flow_id: str) -> Optional[FlowContext]:
        return self._contexts.pop(mitm_flow_id, None)

    def __len__(self) -> int:
        return len(self._contexts)
