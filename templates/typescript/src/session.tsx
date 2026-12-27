import { Code, ConnectError } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { Dialog } from "radix-ui";
import { useRef, useState } from "react";
import { Button } from "@/components/ui/button.js";

export function failure(error: unknown) {
  switch (ConnectError.from(error).code) {
    case Code.Canceled:
      return "";
    case Code.NotFound:
      return "记录已不存在，请刷新。";
    case Code.Unauthenticated:
      return window.isSecureContext ? "令牌无效，请重试。" : "请通过 HTTPS 访问。";
    case Code.PermissionDenied:
      return "没有操作权限。";
    case Code.ResourceExhausted:
      return "请求过于频繁，请稍后重试。";
    case Code.InvalidArgument:
      return "请检查填写的内容。";
    case Code.DeadlineExceeded:
      return "请求超时，请重试。";
    default:
      return "连接失败，请稍后重试。";
  }
}

type Ask = { answer: (value: string) => void };

// Keep the bearer token in memory and out of query keys, URLs and browser storage.
export function useSession() {
  const token = useRef("");
  const [signedIn, setSignedIn] = useState(false);
  const [ask, setAsk] = useState<Ask>();
  const [transport] = useState(() =>
    createConnectTransport({
      baseUrl: `${location.origin}/rpc`,
      defaultTimeoutMs: 10_000,
      useBinaryFormat: true,
      interceptors: [
        (next) => (req) => {
          if (token.current) req.header.set("Authorization", `Bearer ${token.current}`);
          else req.header.set("X-SF-Local", "1");
          return next(req);
        },
      ],
    }),
  );

  function signOut() {
    token.current = "";
    setSignedIn(false);
  }

  async function write<T>(call: () => Promise<T>) {
    try {
      return await call();
    } catch (error) {
      if (ConnectError.from(error).code !== Code.Unauthenticated || !window.isSecureContext) throw error;
      signOut();
      token.current = await new Promise<string>((answer) => setAsk({ answer }));
      if (!token.current) throw new ConnectError("canceled", Code.Canceled);
      try {
        const result = await call();
        setSignedIn(true);
        return result;
      } catch (retryError) {
        signOut();
        throw retryError;
      }
    }
  }

  function answer(value: string) {
    ask?.answer(value.trim());
    setAsk(undefined);
  }

  const prompt = (
    <Dialog.Root
      open={Boolean(ask)}
      onOpenChange={(open) => {
        if (!open) answer("");
      }}
    >
      <Dialog.Portal>
        <Dialog.Overlay className="modal-backdrop" />
        <Dialog.Content className="modal-panel" aria-describedby={undefined}>
          <Dialog.Title className="mb-4 text-xl font-bold">需要访问令牌</Dialog.Title>
          <form
            method="post"
            onSubmit={(event) => {
              event.preventDefault();
              answer(String(new FormData(event.currentTarget).get("token")));
            }}
          >
            <label htmlFor="token" className="mb-1.5 block font-medium">
              令牌
            </label>
            <input
              className="task-input"
              type="password"
              autoComplete="current-password"
              id="token"
              name="token"
              required
            />
            <footer className="mt-6 flex flex-wrap justify-end gap-3">
              <Dialog.Close asChild>
                <Button variant="secondary">取消</Button>
              </Dialog.Close>
              <Button type="submit">继续</Button>
            </footer>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );

  return { transport, signedIn, write, signOut, prompt };
}
