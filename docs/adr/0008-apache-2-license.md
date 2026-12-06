# Cago 使用 Apache-2.0 许可证

Cago 以 Apache-2.0 许可证开源，与它的基础 Lima 保持一致。这样 Cago 和 Lima 之间可以双向移植代码、向上游贡献补丁，没有许可证上的障碍。Apache-2.0 还带有专利授权条款，比 MIT 更适合基础设施类项目。不选 GPL 或 AGPL，是为了不妨碍企业使用和集成。

## 后果

- 随 Windows 安装包分发的 QEMU 是 GPL 许可，必须同时提供对应的源码或注明获取方式。
- 嵌入的 Mutagen 只使用 MIT 许可的部分（ADR-0013）。
