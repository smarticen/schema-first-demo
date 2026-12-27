import type { DescMessage } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { QueryClient, QueryClientProvider, useMutation } from "@tanstack/react-query";
import {
  Check,
  ChevronDown,
  CodeXml,
  Copy,
  LoaderCircle,
  LockKeyhole,
  Radio,
  RotateCcw,
  Send,
  Square,
} from "lucide-react";
import { type ComponentProps, StrictMode, useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import { Button } from "@/components/ui/button.js";
import { policies } from "./gen/sdk.js";
import { catalog, fieldType, InputError, initialJSON, type Method, operation, prepare } from "./rpc.js";
import { useSession } from "./session.js";

const client = new QueryClient();
const methods = catalog.reduce((total, item) => total + item.methods.length, 0);

function Selector({ label, ...props }: ComponentProps<"select"> & { label: string }) {
  return (
    <label className="grid min-w-0 gap-2 font-semibold">
      {label}
      <span className="relative min-w-0">
        <select
          className="task-input appearance-none pe-11 font-normal forced-colors:appearance-auto"
          {...props}
        />
        <ChevronDown
          aria-hidden
          className="pointer-events-none absolute end-4 top-1/2 size-4 -translate-y-1/2 forced-colors:hidden"
        />
      </span>
    </label>
  );
}

function Fields({ schema }: { schema: DescMessage }) {
  if (!schema.fields.length) return null;
  return (
    <details className="group border-t border-border text-sm">
      <summary className="flex min-h-12 cursor-pointer list-none items-center justify-between gap-2 px-4 text-muted-foreground hover:text-primary">
        字段 · {schema.fields.length}
        <ChevronDown aria-hidden className="size-4 group-open:rotate-180" />
      </summary>
      <dl className="grid gap-2 px-4 pb-4 font-mono text-xs wrap-anywhere">
        {schema.fields.map((field) => (
          <div key={field.number} className="flex flex-wrap justify-between gap-x-3 gap-y-1">
            <dt className="font-semibold">{field.jsonName}</dt>
            <dd className="text-muted-foreground">
              {field.oneof && `oneof ${field.oneof.name} · `}
              {fieldType(field)}
            </dd>
          </div>
        ))}
      </dl>
    </details>
  );
}

function CopyOutput({ value }: { value: string }) {
  const [notice, setNotice] = useState("");
  useEffect(() => {
    if (!notice) return;
    const timer = setTimeout(() => setNotice(""), 1500);
    return () => clearTimeout(timer);
  }, [notice]);
  if (!navigator.clipboard) return null;
  return (
    <Button
      size="icon"
      variant="ghost"
      aria-label="复制响应"
      title="复制响应"
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(value);
          setNotice("已复制");
        } catch {
          setNotice("复制失败");
        }
      }}
    >
      <span role="status" className="sr-only">
        {notice}
      </span>
      {notice === "已复制" ? <Check aria-hidden /> : <Copy aria-hidden />}
    </Button>
  );
}

function describe(error: Error) {
  if (error instanceof ConnectError) {
    if (error.code === Code.Unimplemented) return "Unimplemented · 此方法尚未实现";
    return `${Code[error.code]} · ${error.rawMessage}`;
  }
  return error.message;
}

function Exchange({ method, session }: { method: Method; session: ReturnType<typeof useSession> }) {
  const path = operation(method);
  const [source, setSource] = useState(() => initialJSON(method.input));
  const [frames, setFrames] = useState<string[]>([]);
  const controller = useRef<AbortController | null>(null);
  useEffect(() => () => controller.current?.abort(), []);
  const call = useMutation({
    retry: false,
    gcTime: 0,
    networkMode: "always",
    mutationFn: async (signal: AbortSignal) => {
      const send = prepare(method, source);
      await session.write(() =>
        send(session.transport, signal, (frame) => setFrames((rows) => [...rows, frame])),
      );
    },
    onSettled: () => {
      controller.current?.abort();
      controller.current = null;
    },
  });
  const pending = call.isPending;
  const canceled = call.error && ConnectError.from(call.error).code === Code.Canceled;
  const inputError = call.error instanceof InputError;
  const error = call.error && !canceled ? describe(call.error) : "";
  const response = frames.join("\n\n");
  const status = canceled
    ? "已取消"
    : error
      ? "请求失败"
      : pending
        ? "接收中"
        : call.isSuccess
          ? "已完成"
          : "";
  return (
    <form
      method="post"
      onSubmit={(event) => {
        event.preventDefault();
        if (controller.current) return;
        controller.current = new AbortController();
        setFrames([]);
        call.mutate(controller.current.signal);
      }}
    >
      <div className="my-5 flex flex-wrap items-center gap-3">
        <div className="flex min-w-0 flex-1 items-center gap-2 text-xs @lg:text-sm">
          {policies[path]?.public === false && (
            <LockKeyhole aria-label="需要授权" className="size-4 shrink-0" />
          )}
          <code className="wrap-anywhere text-balance text-muted-foreground">
            /rpc/{method.parent.typeName.slice(0, -method.parent.name.length)}
            <wbr />
            {method.parent.name}
            <wbr />/{method.name}
          </code>
          {method.methodKind === "server_streaming" && (
            <Radio aria-label="服务端流" className="size-4 shrink-0" />
          )}
        </div>
        {pending ? (
          <Button variant="secondary" onClick={() => controller.current?.abort()}>
            <Square aria-hidden />
            取消
          </Button>
        ) : (
          <Button type="submit" aria-keyshortcuts="Control+Enter Meta+Enter">
            <Send aria-hidden />
            发送
          </Button>
        )}
      </div>
      <div className="grid items-start gap-5 @3xl:grid-cols-2">
        <section className="min-w-0 rounded-2xl border border-border">
          <div className="flex min-h-15 items-center gap-2 ps-4 pe-1">
            <label htmlFor="request" className="shrink-0 font-semibold">
              请求
            </label>
            <code className="me-auto truncate text-xs text-muted-foreground" title={method.input.typeName}>
              {method.input.name}
            </code>
            <Button
              size="icon"
              variant="ghost"
              aria-label="重置请求"
              title="重置请求"
              disabled={pending}
              onClick={() => {
                setSource(initialJSON(method.input));
                call.reset();
                setFrames([]);
              }}
            >
              <RotateCcw aria-hidden />
            </Button>
          </div>
          <textarea
            id="request"
            value={source}
            spellCheck={false}
            autoCapitalize="off"
            autoComplete="off"
            readOnly={pending}
            aria-invalid={inputError}
            aria-describedby={inputError ? "input-error" : undefined}
            className="block min-h-52 w-full resize-y bg-muted p-4 font-mono text-sm leading-6 @3xl:min-h-72"
            onChange={(event) => {
              setSource(event.target.value);
              if (!call.isIdle) {
                call.reset();
                setFrames([]);
              }
            }}
            onKeyDown={(event) => {
              if ((event.ctrlKey || event.metaKey) && event.key === "Enter") {
                event.preventDefault();
                event.currentTarget.form?.requestSubmit();
              }
            }}
          />
          {inputError && (
            <p id="input-error" role="alert" className="p-4 text-sm wrap-anywhere text-destructive">
              {error}
            </p>
          )}
          <Fields schema={method.input} />
        </section>
        <section className="min-w-0 rounded-2xl border border-border">
          <div className="flex min-h-15 items-center gap-2 ps-4 pe-2">
            <h2 className="shrink-0 font-semibold">响应</h2>
            <code className="me-auto truncate text-xs text-muted-foreground" title={method.output.typeName}>
              {method.output.name}
            </code>
            <span role="status" className="flex shrink-0 items-center gap-1 text-sm text-muted-foreground">
              {pending && <LoaderCircle aria-hidden className="size-4 motion-safe:animate-spin" />}
              {status}
              {method.methodKind === "server_streaming" && frames.length > 0 && ` · ${frames.length} 条`}
            </span>
            {response && !pending && <CopyOutput value={response} />}
          </div>
          <div className="max-h-96 min-h-52 overflow-auto bg-muted p-4 text-sm leading-6 wrap-anywhere @3xl:min-h-72">
            {response && <pre className="whitespace-pre-wrap">{response}</pre>}
            {error && !inputError && (
              <p role="alert" className="text-destructive">
                {error}
              </p>
            )}
            {!response && !error && !pending && (
              <p className="text-muted-foreground">{call.isSuccess ? "未返回消息" : "暂无响应"}</p>
            )}
          </div>
          <Fields schema={method.output} />
        </section>
      </div>
    </form>
  );
}

function App() {
  const session = useSession();
  const [method, setMethod] = useState(catalog[0]?.methods[0]);
  const selected = catalog.find((item) => item.service === method?.parent);
  return (
    <main className="@container mx-auto max-w-5xl bg-card sm:rounded-3xl sm:shadow-[0_1rem_3.5rem_#1e383010]">
      <header className="flex min-h-40 flex-col items-start justify-center gap-2 rounded-t-[inherit] bg-sky-paper bg-[url(/ridge.svg)] bg-size-[61%_auto] bg-right-bottom bg-no-repeat px-5 py-6 @lg:min-h-44 @lg:bg-size-[52%_auto] @lg:px-10 @3xl:bg-size-[auto_100%]">
        <div className="flex items-center gap-2 text-sm font-semibold text-primary">
          <CodeXml aria-hidden className="size-5" />
          Connect RPC
        </div>
        <h1 className="text-3xl font-bold tracking-wide @lg:text-4xl">接口工作台</h1>
        <p className="text-sm text-muted-foreground">
          {catalog.length} 个服务 · {methods} 个方法
        </p>
      </header>
      <div className="px-5 py-6 @lg:px-10 @lg:py-8">
        {method && selected ? (
          <>
            <div className="grid gap-4 @lg:grid-cols-[3fr_2fr]">
              <Selector
                label="服务"
                value={method.parent.typeName}
                onChange={(event) =>
                  setMethod(
                    catalog.find(({ service }) => service.typeName === event.target.value)?.methods[0],
                  )
                }
              >
                {catalog.map(({ service }) => (
                  <option key={service.typeName}>{service.typeName}</option>
                ))}
              </Selector>
              <Selector
                label="方法"
                value={method.name}
                onChange={(event) => setMethod(selected.methods.find((m) => m.name === event.target.value))}
              >
                {selected.methods.map((m) => (
                  <option key={m.name} value={m.name}>
                    {m.name}
                    {m.methodKind === "server_streaming" && " · 服务端流"}
                  </option>
                ))}
              </Selector>
            </div>
            <Exchange key={operation(method)} method={method} session={session} />
          </>
        ) : (
          <p>暂无浏览器可调用的方法。</p>
        )}
        {session.signedIn && (
          <Button variant="ghost" className="mt-4" onClick={session.signOut}>
            退出登录
          </Button>
        )}
      </div>
      {session.prompt}
    </main>
  );
}

const root = document.getElementById("root");
if (root)
  createRoot(root).render(
    <StrictMode>
      <QueryClientProvider client={client}>
        <App />
      </QueryClientProvider>
    </StrictMode>,
  );
