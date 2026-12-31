// 仅在编辑器预览 iframe 加载。先挂载节点、交互与状态同步，再通知宿主握手。
import { startBridge } from "./bridge/channel.js";
import { installQueries } from "./bridge/nodes.js";
import { scheduleBridgeScrollReport } from "./bridge/sync.js";

installQueries(scheduleBridgeScrollReport);
startBridge();
