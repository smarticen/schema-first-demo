import {
  LoginAccountForm,
  RegisterAccountForm,
  ForgotPasswordForm,
  ResetPasswordForm,
} from "@gen/pages/views/accounts";
import assert from "node:assert/strict";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { createElement } from "react";
import { starterTemplates } from "../src/data/starterTemplates";
import { Options } from "../src/components/controls";
import {
  AcceptInvitationForm,
  ChangePasswordForm,
  InviteMemberForm,
} from "../src/components/AccountForms";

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
  assert.match(pwdHtml, /minLength="8"/);

  const acceptHtml = renderToStaticMarkup(
    createElement(AcceptInvitationForm, { onSubmit: () => undefined }),
  );
  assert.match(acceptHtml, /name="token"/);

  const inviteHtml = renderToStaticMarkup(
    createElement(InviteMemberForm, {
      owner: false,
      onSubmit: () => undefined,
    }),
  );
  assert.match(inviteHtml, /name="email"/);
  assert.match(inviteHtml, /name="role"/);
  assert.match(inviteHtml, /读者/);

  assert.doesNotMatch(inviteHtml, /管理员|编辑者|创建者/);
  const ownerHtml = renderToStaticMarkup(
    createElement(InviteMemberForm, { owner: true, onSubmit: () => undefined }),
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
  assert.doesNotMatch(login, /name="name"/);
  const register = renderToStaticMarkup(
    createElement(RegisterAccountForm, props),
  );
  assert.match(register, /name="name".*name="email".*name="passphrase"/);
  assert.match(register, /minLength="8".*autoComplete="new-password"/);
  const forgot = renderToStaticMarkup(createElement(ForgotPasswordForm, props));
  assert.match(forgot, /name="email"/);
  assert.doesNotMatch(forgot, /type="password"/);
  const reset = renderToStaticMarkup(createElement(ResetPasswordForm, props));
  assert.match(reset, /autoComplete="new-password"[^>]*name="replacement"/);
  assert.doesNotMatch(reset, /name="email"|known@example.test|name="token"/);
});
