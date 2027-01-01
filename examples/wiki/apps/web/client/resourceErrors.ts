import { getOption, type DescEnumValue } from "@bufbuild/protobuf";
import { Code } from "@connectrpc/connect";
import { code } from "./errors/errors_pb.js";
import type { ErrorContract } from "./rpc.js";
import {
  ErrorReason as Meta,
  ErrorReasonSchema as MetaErrors,
} from "./metaschema/v1/error_reason_pb.js";
import {
  ErrorReason as Source,
  ErrorReasonSchema as SourceErrors,
} from "./source/v1/error_reason_pb.js";
import {
  ErrorReason as Space,
  ErrorReasonSchema as SpaceErrors,
} from "./space/v1/error_reason_pb.js";
import {
  ErrorReason as Wiki,
  ErrorReasonSchema as WikiErrors,
} from "./wiki/v1/error_reason_pb.js";

// The wire name, value and HTTP status belong to the protobuf enum.
// Public messages, translation keys and retry policy belong to the application.
const grpcStatuses = new Map([
  [400, Code.InvalidArgument],
  [404, Code.NotFound],
  [409, Code.Aborted],
]);

function contract(
  reason: DescEnumValue,
  i18nKey: string,
  message: string,
  retryable = false,
): ErrorContract {
  const status = getOption(reason, code);
  const grpcCode = grpcStatuses.get(status);
  if (grpcCode === undefined)
    throw new Error("Unmapped status for " + reason.name);
  return {
    enum: reason.parent.typeName,
    name: reason.name,
    reason: reason.name,
    number: reason.number,
    status,
    grpcCode,
    message,
    i18nKey,
    retryable,
    faultClass: 0,
  };
}

export const errorContracts: readonly ErrorContract[] = [
  contract(
    MetaErrors.value[Meta.META_SCHEMA_INVALID_ARGUMENT],
    "err.meta_schema.invalid_argument",
    "invalid meta schema argument",
  ),
  contract(
    MetaErrors.value[Meta.META_SCHEMA_NOT_FOUND],
    "err.meta_schema.not_found",
    "meta schema not found",
  ),
  contract(
    MetaErrors.value[Meta.META_SCHEMA_VERSION_CONFLICT],
    "err.meta_schema.version_conflict",
    "meta schema version conflict",
    true,
  ),
  contract(
    SourceErrors.value[Source.SOURCE_INVALID_ARGUMENT],
    "err.source.invalid_argument",
    "invalid source argument",
  ),
  contract(
    SourceErrors.value[Source.SOURCE_NOT_FOUND],
    "err.source.not_found",
    "source not found",
  ),
  contract(
    SpaceErrors.value[Space.SPACE_INVALID_ARGUMENT],
    "err.space.invalid_argument",
    "invalid space argument",
  ),
  contract(
    SpaceErrors.value[Space.SPACE_NOT_FOUND],
    "err.space.not_found",
    "space not found",
  ),
  contract(
    SpaceErrors.value[Space.SPACE_VERSION_CONFLICT],
    "err.space.version_conflict",
    "space version conflict",
    true,
  ),
  contract(
    WikiErrors.value[Wiki.WIKI_PAGE_INVALID_ARGUMENT],
    "err.wiki_page.invalid_argument",
    "invalid wiki page argument",
  ),
  contract(
    WikiErrors.value[Wiki.WIKI_PAGE_NOT_FOUND],
    "err.wiki_page.not_found",
    "wiki page not found",
  ),
  contract(
    WikiErrors.value[Wiki.WIKI_PAGE_VERSION_CONFLICT],
    "err.wiki_page.version_conflict",
    "wiki page version conflict",
    true,
  ),
  contract(
    WikiErrors.value[Wiki.READING_LIST_NOT_FOUND],
    "err.reading_list.not_found",
    "reading list not found",
  ),
  contract(
    WikiErrors.value[Wiki.READING_LIST_INVALID_ARGUMENT],
    "err.reading_list.invalid_argument",
    "invalid reading list argument",
  ),
  contract(
    WikiErrors.value[Wiki.READING_LIST_VERSION_CONFLICT],
    "err.reading_list.version_conflict",
    "reading list version conflict",
  ),
  contract(
    WikiErrors.value[Wiki.READING_LIST_DUPLICATE_TITLE],
    "err.reading_list.duplicate_title",
    "duplicate reading list title",
  ),
  contract(
    WikiErrors.value[Wiki.READING_LIST_PAGE_UNAVAILABLE],
    "err.reading_list.page_unavailable",
    "reading list page unavailable",
  ),
];
