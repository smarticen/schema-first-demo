import { mountApp } from "@client/pages/App";
import { Workspace } from "./app/KnowledgeBase";
import { transport } from "./data/api";
import { Gate } from "./features/Accounts";
import "./style.css";

mountApp({
  transport,
  children: <Gate>{(user) => <Workspace key={user.email} user={user} />}</Gate>,
});
