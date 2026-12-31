# Wiki 字段取值与操作指南

本文列出当前界面识别的取值。开放的字符串字段可能包含旧值或扩展值。成员权限和可用操作由服务端检查。

## 蓝图变更预览

字段为 `metaschema.v1.SchemaChange.strategy`。

- `"add"`　新增类型
- `"lazy"`　后续更新时补充
- `"migrate"`　迁移已有内容
- `"rebuild"`　重新核验内容
- `"unchanged"`　与线上一致
- `"archive"`　归档页面
- `"unresolved"`　待确认处理方式
- `"merge"`　合并类型
- `"delete"`　移除页面
- `"obsolete"`　移除过期目标
- `"restore"`　移除过期目标

## 事实查询结果

字段为 `metaschema.v1.FactDecision.status`。

- `"certain"`　有确定值
- `"conflict"`　原件说法不一
- `"incomplete"`　条件不完整
- `"unavailable"`　依据不足
- `"pending"`　等待核对
- `"unknown"`　未找到对应声明

## 图谱标记

字段为 `wiki.v1.SpaceGraphRequest.highlight`。

- `""`　全部
- `"isolated"`　孤岛页
- `"conflict"`　来源冲突页

## 刷新阶段

字段为 `refresh.v1.RefreshRun.phase`。

- `"sync"`　同步原稿
- `"compile"`　编译知识
- `"publish"`　发布 Wiki

## 取值来源

字段为 `metaschema.v1.PropertyDef.value_policy`。

- `"free"`　开放填写
- `"suggested"`　推荐清单
- `"strict"`　仅限清单

## 页面质量

字段为 `wiki.v1.PageListing.quality`。

- `"quoted"`　据原文整理
- `"current"`　当前发布
- `"verified"`　当前发布
- `"conflict"`　有冲突
- `"pending"`　原稿有更新
- `"questioned"`　有异议
- `"limited"`　需核对适用条件与证据
- `"raw"`　原文

## 刷新结果

字段为 `refresh.v1.RefreshRun.state`。

- `"failed"`　失败
- `"succeeded"`　已完成
- `"partial"`　部分完成
- `"running"`　正在更新
- `"interrupted"`　已中断

## 蓝图停用与恢复

字段为 `metaschema.v1.RetireSchemaRequest.strategy`。

- `"archive"`　归档 · 仍可在归档中查阅
- `"merge"`　合并到其他主题类型
- `"delete"`　删除页面 · 保留原稿
- `"restore"`　撤销退役

## 内容结构

字段为 `metaschema.v1.ContentBlockDef.rule`。

- `"summary"`　段落
- `"procedure"`　操作步骤
- `"items"`　列表

## 案例操作

写入 `wiki.v1.WriteCaseRequest.action` 时使用以下标识。

- `create`　新建
- `update`　替换全文
- `append`　追加

## 治理项与处理建议

`metaschema.v1.GovernanceIssue.kind` 按界面显示顺序排列。

- **来源冲突**（`conflict`）　对照分歧双方的原文，在来源中修订后重新同步。
- **同步失败**（`source_sync_failed`）　检查来源内容、连接权限和同步范围后重试。
- **解析异常**（`parse_error`）　核对原始文件格式、内容和结构化声明，修正后重新同步。
- **陈旧页面**（`stale`）　核对原文是否仍然适用。超过时限只提醒复查。
- **待确认实体**（`pending_entity`）　核对实体和别名，在页面蓝图中维护实体清单，或修正原稿归类。
- **待确认选项**（`suggested_value`）　确认原值后补充字段选项，或修正原稿的属性。
- **归类待定**（`ambiguous_type`）　多个页面类型匹配了这份原稿，请指定归类。
- **原件异常**（`document_error`）　早期记录没有区分下载与解析失败，请检查该原件后重试。
- **更新受阻**（`refresh_error`）　查看更新记录，核对原稿和当前页面蓝图。
- **其他事项**（`other`）　核对原文与页面蓝图。
