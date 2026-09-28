/**
 * CA-21: a repository imports the use-cases ring only through its contract — here, the port
 * module itself (`ports/`) — never an interactor or a policy module.
 */
import { type OkPort, type OkRecord } from "../../use-cases/ports/ok-port";

export class OkRepository implements OkPort {
  async save(record: OkRecord): Promise<void> {
    void record;
  }
}
