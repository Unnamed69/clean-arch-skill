import { describe, expect, it } from "vitest";
import { GreetingPolicy } from "../../../../src/use-cases/greetings/greeting-policy";
import { CreateGreeting } from "../../../../src/use-cases/greetings/create-greeting";
import { FakeGreetingStore, FakeNotifier } from "../../../support/fakes";

describe("CreateGreeting", () => {
  it("renders a message and reports the notifier result", async () => {
    const interactor = new CreateGreeting(new FakeGreetingStore(), new FakeNotifier(true), new GreetingPolicy());

    const response = await interactor.execute("Ada");

    expect(response.message).toBe("Hello, Ada!");
    expect(response.notified).toBe(true);
    expect(response.id).toBeTruthy();
  });

  it("surfaces a declined notification", async () => {
    const interactor = new CreateGreeting(new FakeGreetingStore(), new FakeNotifier(false), new GreetingPolicy());

    const response = await interactor.execute("Grace");

    expect(response.notified).toBe(false);
  });

  it("rejects an empty name", async () => {
    const interactor = new CreateGreeting(new FakeGreetingStore(), new FakeNotifier(), new GreetingPolicy());

    await expect(interactor.execute("   ")).rejects.toThrow();
  });
});
