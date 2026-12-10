import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { expect, it } from "vitest";
import { WatchLibrary } from "../src/client/pages/WatchLibrary";
import { WatchStage } from "../src/client/pages/WatchStage";

const folder = { id: "folder_123", url: "https://www.bilibili.com/bangumi/play/ss959", title: "Angel Beats!", shared: true, folder: true };
const send = () => {};

it("keeps sign-in controls inside the host's add-media panel", () => {
  for (const owner of [true, false]) {
    const room = renderToStaticMarkup(createElement(WatchStage, { state: {type: "presenter-state", mode: "watch", queue: [folder]}, members: [], owner, send, chat: null }));
    expect(room).not.toMatch(/SESSDATA|account settings|Bilibili sign-in|账号管理|B 站登录/i);
    if (!owner) expect(room).not.toMatch(/shared account|personal playback|共享来源|个人播放/i);
    const library = renderToStaticMarkup(createElement(WatchLibrary, { owner, folder: owner ? undefined : folder, account: null, setAccount: send, roomSize: 1, send, close: send }));
    expect(library.includes("SESSDATA")).toBe(owner);
    if (!owner) expect(library).not.toMatch(/QR code|sign-in|扫码登录|共享我的凭证/i);
  }
});
