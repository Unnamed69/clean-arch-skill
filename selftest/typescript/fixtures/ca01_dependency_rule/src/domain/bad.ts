import { OkDto } from "../use-cases/ok";

export interface BadWrapsDto {
  readonly dto: OkDto;
}
