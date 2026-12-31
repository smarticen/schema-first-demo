import { roleLabels } from "@client/wiki/rules";

// These are display choices only. The server authorizes each invitation.
export function invitationRoles(role: string): [string, string][] {
  return role === "owner"
    ? Object.entries({ ...roleLabels, owner: "创建者" }).reverse()
    : [["viewer", roleLabels.viewer!]];
}
