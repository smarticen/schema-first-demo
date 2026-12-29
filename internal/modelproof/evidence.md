# 复核本次建模与代码生成

在安装 elan 和 Lake 的机器上，对可信导出运行 `sh replay.sh`。脚本在新临时目录内从源码编译，使用 `lean-toolchain` 指定的 Lean 版本。无需安装 sf、Go、Node 或应用依赖。首次使用可能需要下载 Lean。

- `descriptor.binpb` 是送检的完整 FileDescriptorSet，`entries.json` 给出参与生成的文件。请与实际构建输入比对。
- `reference.binpb` 来自框架固定版本的 sf、Kratos 和 Google 绑定，供原始输入的选项结构检查使用。
- `Application.lean` 包含保留的 Protobuf 原始字段、部署语言、模型、观测及证明。`SfCore/` 提供透明定义。
- `Obligations.lean` 按类型复核声明。它的 `main` 重新扫描描述符和原始探针输出，并逐项比对证书。
- 指定 `--refinement` 时，`Implementation.lean` 保存项目提供的 Lean 程序和证明，`RefinementCheck.lean` 按服务全名检查全部已声明的行为契约。证书记录两份源码的 SHA-256。重放会执行这两份文件，需事先审查。
- `go.json`、`client.json`、`node.json` 分别是 Go、浏览器 SDK 和 Node 后端的报告，按实际检查范围提供。纯模型检查没有运行时报告。
- `client-wire.json` 和 `node-wire.json` 保存送入编解码器的合成挑战。
- `go-runtime.txt` 是 Go 构造器所在的生成源码。没有生成运行时的 Go 项目保留空文件。

重放检查给定报告与模型之间的一致性。它无法确认采样时确实运行了指定二进制、探针没有漏报，或自定义业务实现满足全部执行轨迹。需要确认观测来源时，请以可信版本的 `sf prove --generated … --check Application.lean` 对原项目重新采样，并传入当时的模型、目标及可选的 `--peer`。已提供精化证明时，复核也需显式传入当时的 `--refinement FILE`。用 `--check-evidence DIR` 可比对整个导出目录。业务与生成模块分离时，可对同一份项目源码和实现执行 `sf verify --check-evidence DIR`，在重新构建的过程中采样。

导出包含源注解、描述符及运行观测。请按源码的访问范围保存。Lean 源码和脚本可执行，使用第三方导出前应审查来源。
