from __future__ import annotations

import pytest

from app.use_cases.greetings.create_greeting import CreateGreeting
from app.use_cases.greetings.policies.greeting_renderer import GreetingRenderer
from tests.support.fakes import FakeGreetingStore, FakeNotifier


async def test_create_greeting_renders_message_and_reports_notifier_result() -> None:
    interactor = CreateGreeting(FakeGreetingStore(), FakeNotifier(delivered=True), GreetingRenderer())

    response = await interactor.execute("Ada")

    assert response.message == "Hello, Ada!"
    assert response.notified is True
    assert response.id  # opaque, just non-empty


async def test_create_greeting_surfaces_a_declined_notification() -> None:
    interactor = CreateGreeting(FakeGreetingStore(), FakeNotifier(delivered=False), GreetingRenderer())

    response = await interactor.execute("Grace")

    assert response.notified is False


async def test_create_greeting_rejects_an_empty_name() -> None:
    interactor = CreateGreeting(FakeGreetingStore(), FakeNotifier(), GreetingRenderer())

    with pytest.raises(ValueError):
        await interactor.execute("   ")
