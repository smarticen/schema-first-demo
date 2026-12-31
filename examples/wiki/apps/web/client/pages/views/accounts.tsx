/** @jsxRuntime automatic */
import type { ReactNode } from "react";
import { getOption, type DescField, type DescMethodUnary, type MessageInitShape, type MessageShape } from "@bufbuild/protobuf";
import { field as validation } from "@bufbuild/protovalidate/gen/buf/validate/validate_pb.js";
import type { ConnectError } from "@connectrpc/connect";
import { useValidatedMutation } from "@client/pages/controls";
import { useIsMutating } from "@tanstack/react-query";
import * as rpc from "@client/space/v1/space-SpaceService_connectquery";

// HTML minLength counts UTF-16 code units. The RPC compares UTF-8 bytes.
function passwordHint(field: DescField, label = "") {
  const rules = getOption(field, validation).type;
  if (rules.case !== "string") return label;
  const { minBytes, maxBytes } = rules.value;
  return minBytes && maxBytes ? label + minBytes + " 至 " + maxBytes + " 字节" : label;
}

export const labels = {
  forgot: "忘记密码",
  login: "登录",
  register: "注册账号",
  reset: "重置密码",
};
export type AuthPage = keyof typeof labels;

type Props<T> = {
  busy?: boolean;
  error?: ReactNode;
  onSubmit(values: T): void;
};

type FormProps<M extends DescMethodUnary, K extends keyof MessageShape<M["input"]>> =
  Props<Pick<MessageShape<M["input"]>, K>>;
type EmailProps = { email: string; edit(value: string): void };
type RoleProps = { roles: [string, string][] };
type AuthState = { busy: boolean; error?: ReactNode; onError(error: ConnectError): void };
type DialogState = { renderError?(error: ConnectError): ReactNode };

function AccountForm(props: Props<FormData> & { submit: string; children: ReactNode }) {
  return (
    <form className="stack" onSubmit={event => {
      event.preventDefault();
      if (!props.busy) props.onSubmit(new FormData(event.currentTarget));
    }}>
      {props.children}
      {props.error}
      <button disabled={props.busy} className="btn btn-primary">{props.submit}</button>
    </form>
  );
}

function AuthEmail({ field, email, edit }: EmailProps & { field: DescField }) {
  return (
    <label>
      邮箱
      <input type="email" required className="input" name={field.name}
        autoComplete="email" value={email} onChange={e => edit(e.target.value)} />
    </label>
  );
}

function AuthPassword({ field, current }: { field: DescField; current?: boolean }) {
  return (
    <label>
      {field.name === "replacement" ? "新密码" : "密码"}
      <input required className="input" type="password" name={field.name}
        autoComplete={current ? "current-password" : "new-password"} placeholder={passwordHint(field)} />
    </label>
  );
}

function formValue(data: FormData, field: DescField) {
  return String(data.get(field.name) ?? "");
}

// Bind the fields owned by each form to its RPC. The caller may supply only
// the remaining input (for example, a reset token or workspace ID).
type Action<M extends DescMethodUnary, Fields extends PropertyKey> = {
  input?: Omit<MessageInitShape<M["input"]>, Fields | "$typeName" | "$unknown">;
  onSaved(value: MessageShape<M["output"]>): void | Promise<void>;
};
const authKey = ["account", "sign-in"] as const;

function authOptions({ onError }: AuthState, onSettled: () => void) {
  return { mutationKey: authKey, onError, onSettled };
}

function formState(props: AuthState | DialogState, request: { isPending: boolean; error: ConnectError | null }) {
  const { isPending, error } = request;
  if ("onError" in props) return { busy: props.busy || isPending, error: props.error };
  return { busy: isPending, error: error && (props.renderError?.(error) ?? error.rawMessage) };
}

type AcceptInvitationFields = "token";
type AcceptInvitationActionProps = Action<typeof rpc.acceptInvitation, AcceptInvitationFields>;
export function AcceptInvitationForm(props: FormProps<typeof rpc.acceptInvitation, AcceptInvitationFields>) {
  const fields = rpc.acceptInvitation.input.field;
  return (
    <AccountForm {...props} submit={ "确定" } onSubmit={ data => props.onSubmit({
      token: formValue(data, fields.token),
      })}>
      <label className="control">邀请码<input required className="input" name={fields.token.name} /></label>
      </AccountForm>
  );
}

export function AcceptInvitationAction(props: AcceptInvitationActionProps & DialogState) {
  const request = useValidatedMutation(rpc.acceptInvitation, {
    gcTime: 0,
    onSuccess: props.onSaved,
  });
  return <AcceptInvitationForm
    {...props}
    {...formState(props, request)}
    onSubmit={values => request.mutate({ ...props.input, ...values })}
  />;
}
type ChangePasswordFields = "passphrase" | "replacement";
type ChangePasswordActionProps = Action<typeof rpc.changePassword, ChangePasswordFields>;
export function ChangePasswordForm(props: FormProps<typeof rpc.changePassword, ChangePasswordFields>) {
  const fields = rpc.changePassword.input.field;
  return (
    <AccountForm {...props} submit={ "保存并重新登录" } onSubmit={ data => props.onSubmit({
      passphrase: formValue(data, fields.passphrase),
      replacement: formValue(data, fields.replacement),
      })}>
      <input required className="input" type="password" name={fields.passphrase.name}
        placeholder="原密码" />
      <input required className="input" type="password" name={fields.replacement.name}
        placeholder={passwordHint(fields.replacement, "新密码 ")} />
      </AccountForm>
  );
}

export function ChangePasswordAction(props: ChangePasswordActionProps & DialogState) {
  const request = useValidatedMutation(rpc.changePassword, {
    gcTime: 0,
    onSuccess: props.onSaved,
  });
  return <ChangePasswordForm
    {...props}
    {...formState(props, request)}
    onSubmit={values => request.mutate({ ...props.input, ...values })}
  />;
}
type ForgotPasswordFields = "email";
type ForgotPasswordActionProps = Action<typeof rpc.forgotPassword, ForgotPasswordFields>;
export function ForgotPasswordForm(props: FormProps<typeof rpc.forgotPassword, ForgotPasswordFields> & EmailProps) {
  const fields = rpc.forgotPassword.input.field;
  return (
    <AccountForm {...props} submit={ "发送重置邮件" } onSubmit={ () => props.onSubmit({
      email: props.email,
      })}>
      <AuthEmail field={fields.email} {...props} />
      </AccountForm>
  );
}

export function ForgotPasswordAction(props: ForgotPasswordActionProps & AuthState & EmailProps) {
  const request = useValidatedMutation(rpc.forgotPassword, {
    gcTime: 0,
    onSuccess: props.onSaved,
    ...authOptions(props, (): void => request.reset()),
  });
  return <ForgotPasswordForm
    {...props}
    {...formState(props, request)}
    onSubmit={values => request.mutate({ ...props.input, ...values })}
  />;
}
type InviteMemberFields = "email" | "role";
type InviteMemberActionProps = Action<typeof rpc.inviteMember, InviteMemberFields>;
export function InviteMemberForm(props: FormProps<typeof rpc.inviteMember, InviteMemberFields> & RoleProps) {
  const fields = rpc.inviteMember.input.field;
  return (
    <AccountForm {...props} submit={ "确定" } onSubmit={ data => props.onSubmit({
      email: formValue(data, fields.email),
      role: formValue(data, fields.role),
      })}>
      <label className="control">邮箱<input type="email" required className="input" name={fields.email.name} /></label>
      <select className="input" aria-label="成员权限" name={fields.role.name}>
        {props.roles.map(([key, title]) =>
          <option key={key} value={key}>{title}</option>)}
      </select>
      </AccountForm>
  );
}

export function InviteMemberAction(props: InviteMemberActionProps & DialogState & RoleProps) {
  const request = useValidatedMutation(rpc.inviteMember, {
    gcTime: 0,
    onSuccess: props.onSaved,
  });
  return <InviteMemberForm
    {...props}
    {...formState(props, request)}
    onSubmit={values => request.mutate({ ...props.input, ...values })}
  />;
}
type LoginAccountFields = "email" | "passphrase";
type LoginAccountActionProps = Action<typeof rpc.loginAccount, LoginAccountFields>;
export function LoginAccountForm(props: FormProps<typeof rpc.loginAccount, LoginAccountFields> & EmailProps) {
  const fields = rpc.loginAccount.input.field;
  return (
    <AccountForm {...props} submit={ "登录" } onSubmit={ data => props.onSubmit({
      email: props.email,
      passphrase: formValue(data, fields.passphrase),
      })}>
      <AuthEmail field={fields.email} {...props} />
      <AuthPassword field={fields.passphrase} current />
      </AccountForm>
  );
}

export function LoginAccountAction(props: LoginAccountActionProps & AuthState & EmailProps) {
  const request = useValidatedMutation(rpc.loginAccount, {
    gcTime: 0,
    onSuccess: props.onSaved,
    ...authOptions(props, (): void => request.reset()),
  });
  return <LoginAccountForm
    {...props}
    {...formState(props, request)}
    onSubmit={values => request.mutate({ ...props.input, ...values })}
  />;
}
type RegisterAccountFields = "name" | "email" | "passphrase";
type RegisterAccountActionProps = Action<typeof rpc.registerAccount, RegisterAccountFields>;
export function RegisterAccountForm(props: FormProps<typeof rpc.registerAccount, RegisterAccountFields> & EmailProps) {
  const fields = rpc.registerAccount.input.field;
  return (
    <AccountForm {...props} submit={ "注册并登录" } onSubmit={ data => props.onSubmit({
      name: formValue(data, fields.name),
      email: props.email,
      passphrase: formValue(data, fields.passphrase),
      })}>
      <label>姓名<input autoComplete="name" required className="input" name={fields.name.name} /></label>
      <AuthEmail field={fields.email} {...props} />
      <AuthPassword field={fields.passphrase} />
      </AccountForm>
  );
}

export function RegisterAccountAction(props: RegisterAccountActionProps & AuthState & EmailProps) {
  const request = useValidatedMutation(rpc.registerAccount, {
    gcTime: 0,
    onSuccess: props.onSaved,
    ...authOptions(props, (): void => request.reset()),
  });
  return <RegisterAccountForm
    {...props}
    {...formState(props, request)}
    onSubmit={values => request.mutate({ ...props.input, ...values })}
  />;
}
type ResetPasswordFields = "replacement";
type ResetPasswordActionProps = Action<typeof rpc.resetPassword, ResetPasswordFields>;
export function ResetPasswordForm(props: FormProps<typeof rpc.resetPassword, ResetPasswordFields>) {
  const fields = rpc.resetPassword.input.field;
  return (
    <AccountForm {...props} submit={ "重置密码" } onSubmit={ data => props.onSubmit({
      replacement: formValue(data, fields.replacement),
      })}>
      <AuthPassword field={fields.replacement} />
      </AccountForm>
  );
}

export function ResetPasswordAction(props: ResetPasswordActionProps & AuthState) {
  const request = useValidatedMutation(rpc.resetPassword, {
    gcTime: 0,
    onSuccess: props.onSaved,
    ...authOptions(props, (): void => request.reset()),
  });
  return <ResetPasswordForm
    {...props}
    {...formState(props, request)}
    onSubmit={values => request.mutate({ ...props.input, ...values })}
  />;
}


// Keep all sign-in pages busy while switching between them during a request.
export function AuthForm(props: EmailProps & Omit<AuthState, "busy"> & {
  page: AuthPage;
  actions: {
    forgot: ForgotPasswordActionProps;
    login: LoginAccountActionProps;
    register: RegisterAccountActionProps;
    reset: ResetPasswordActionProps;

  };
}) {
  const busy = useIsMutating({ mutationKey: authKey }) > 0;
  switch (props.page) {
    case "forgot": return <ForgotPasswordAction {...props} {...props.actions.forgot} busy={busy} />;
    case "login": return <LoginAccountAction {...props} {...props.actions.login} busy={busy} />;
    case "register": return <RegisterAccountAction {...props} {...props.actions.register} busy={busy} />;
    case "reset": return <ResetPasswordAction {...props} {...props.actions.reset} busy={busy} />;
    }
}
