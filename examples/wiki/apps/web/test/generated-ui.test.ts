import {
  AcceptInvitationForm,
  ChangePasswordForm,
  InviteMemberForm,
  LoginAccountForm,
  RegisterAccountForm,
  ForgotPasswordForm,
  ResetPasswordForm,
} from "@client/pages/views/accounts";
import assert from "node:assert/strict";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { createElement } from "react";
import { starterTemplates } from "@client/wiki/starters";
import { Options } from "../src/components/controls";
import { invitationRoles } from "../src/components/AccountForms";
import { validate } from "@client/pages/controls";
import { guarded, ui } from "@client/pages/actions";
import { create } from "@bufbuild/protobuf";
import {
  inviteMember,
  registerAccount,
  resetPassword,
  changePassword,
  loginAccount,
} from "@client/space/v1/space-SpaceService_connectquery";

test("generated actions require the active grant and explicit form submission", () => {
  let allowed = false;
  const invite = () =>
    guarded.invite(
      {
        can(method) {
          assert.equal(method, inviteMember);
          return allowed;
        },
      },
      () => assert.fail("render must not execute the action"),
    );
  assert.equal(invite(), null);
  allowed = true;
  const html = renderToStaticMarkup(invite());
  assert.match(html, /邀请成员/);
  assert.match(html, /type="button"/);
  allowed = false;
  assert.equal(invite(), null);
  const submit = renderToStaticMarkup(
    ui.primary("确认", "submit", { disabled: true }),
  );
  assert.match(submit, /type="submit"/);
  assert.match(submit, /disabled=/);
});

test("starter templates expand presets, relations and procedures accurately", () => {
  assert.equal(starterTemplates.length, 5);
  assert.equal(starterTemplates[0]?.title, "空白空间");
  assert.equal(starterTemplates[0]?.pages.length, 0);

  const support = starterTemplates[1]!;
  assert.equal(support.title, "产品与客户支持");
  assert.equal(support.pages.length, 5);
  const guide = support.pages[1]!;
  assert.equal(guide.schemaKey, "type_1");
  assert.equal(guide.properties[0]?.key, "product");
  assert.equal(guide.properties[0]?.targetType, "type_0");
  assert.equal(guide.properties[0]?.multiple, false);
  assert.equal(guide.properties[1]?.refRelationProp, "product.catalog");
  assert.equal(guide.properties[1]?.valuePolicy, "strict");

  const release = support.pages[3]!;
  assert.equal(release.kind, "record");
  assert.equal(release.properties.length, 3);
  assert.equal(release.properties[2]?.valueType, "date");

  const engineering = starterTemplates[2]!;
  assert.equal(engineering.pages[2]?.kind, "record");
  assert.equal(engineering.pages[2]?.properties[0]?.targetType, "type_0");
  assert.equal(engineering.pages[2]?.properties[0]?.multiple, true);
});

test("RPC forms and Options render exact Protobuf-backed controls", () => {
  const pwdHtml = renderToStaticMarkup(
    createElement(ChangePasswordForm, { onSubmit: () => undefined }),
  );
  assert.match(pwdHtml, /name="passphrase"/);
  assert.match(pwdHtml, /name="replacement"/);
  assert.match(pwdHtml, /新密码 8 至 72 字节/);

  const acceptHtml = renderToStaticMarkup(
    createElement(AcceptInvitationForm, { onSubmit: () => undefined }),
  );
  assert.match(acceptHtml, /name="token"/);

  const inviteHtml = renderToStaticMarkup(
    createElement(InviteMemberForm, {
      roles: invitationRoles("admin"),
      onSubmit: () => undefined,
    }),
  );
  assert.match(inviteHtml, /name="email"/);
  assert.match(inviteHtml, /name="role"/);
  assert.match(inviteHtml, /读者/);

  assert.doesNotMatch(inviteHtml, /管理员|编辑者|创建者/);
  const ownerHtml = renderToStaticMarkup(
    createElement(InviteMemberForm, {
      roles: invitationRoles("owner"),
      onSubmit: () => undefined,
    }),
  );
  assert.match(ownerHtml, /读者.*编辑者.*管理员.*创建者/);

  const optHtml = renderToStaticMarkup(
    createElement(
      "select",
      null,
      createElement(Options, { items: { a: "甲", b: "乙" } }),
    ),
  );
  assert.match(optHtml, /<option value="a">甲<\/option>/);
  assert.match(optHtml, /<option value="b">乙<\/option>/);
});

test("session forms preserve autofill, input names, labels and busy state", () => {
  const props = {
    busy: true,
    email: "known@example.test",
    edit: () => undefined,
    onSubmit: () => undefined,
  };
  const login = renderToStaticMarkup(createElement(LoginAccountForm, props));
  assert.match(login, /name="email".*value="known@example.test"/);
  assert.match(login, /autoComplete="current-password"[^>]*name="passphrase"/);
  assert.match(login, /<button disabled="".*>登录<\/button>/);
  assert.doesNotMatch(login, /name="name"|minLength|字节/);
  const register = renderToStaticMarkup(
    createElement(RegisterAccountForm, props),
  );
  assert.match(register, /name="name".*name="email".*name="passphrase"/);
  assert.match(register, /autoComplete="new-password".*8 至 72 字节/);
  assert.doesNotMatch(register, /minLength/);
  const forgot = renderToStaticMarkup(createElement(ForgotPasswordForm, props));
  assert.match(forgot, /name="email"/);
  assert.doesNotMatch(forgot, /type="password"/);
  const reset = renderToStaticMarkup(createElement(ResetPasswordForm, props));
  assert.match(reset, /autoComplete="new-password"[^>]*name="replacement"/);
  assert.doesNotMatch(reset, /name="email"|known@example.test|name="token"/);
});

test("new account passwords use UTF-8 byte limits, preserving login compatibility", async () => {
  for (const check of [
    (passphrase: string) =>
      validate(
        registerAccount.input,
        create(registerAccount.input, { passphrase }),
      ),
    (replacement: string) =>
      validate(
        changePassword.input,
        create(changePassword.input, { replacement }),
      ),
    (replacement: string) =>
      validate(
        resetPassword.input,
        create(resetPassword.input, { replacement }),
      ),
  ]) {
    await assert.rejects(check("中文1"));
    await check("中文12");
    await check("字".repeat(24));
    await assert.rejects(check("字".repeat(24) + "1"));
  }
  await validate(
    loginAccount.input,
    create(loginAccount.input, { passphrase: "short" }),
  );
});
