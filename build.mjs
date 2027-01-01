// Rebuild the public distribution from the repository root. No downloads or
// private workspace inputs. Needs Node.js and Go on PATH.
import { readFileSync, writeFileSync, chmodSync, mkdirSync } from "node:fs";
import { execFileSync } from "node:child_process";
import assert from "node:assert/strict";

const preview = readFileSync("listing.html", "utf8");
const images = Array.from(preview.matchAll(/data:image\/png;base64,([a-zA-Z0-9+/=]+)/g),
  ([, text]) => Buffer.from(text, "base64"));
assert.equal(images.length, 6);
mkdirSync("pro.mira/assets", {recursive:true});
for (const [i,image] of images.entries()) {
  assert.equal(image.subarray(1,4).toString(), "PNG");
  assert.equal(image.readUInt32BE(16), i ? 1600 : image.readUInt32BE(20));
  assert.ok(image.byteLength <= (i ? 1024 : 128)*1024);
  writeFileSync("pro.mira/assets/" + (i ? "shot-" + i : "orbit") + ".png", image);
}
const go = (args, platform={})=>execFileSync("go",args,
  {stdio:"inherit", env:{...process.env, CGO_ENABLED:"0",...platform}});
go(["test","./service"]);
go(["vet","./service"]);
for (const [GOOS,GOARCH,out] of [["windows","amd64","orbit.exe"],["darwin","arm64","orbit"]]){
  go(["build","-buildvcs=false","-trimpath","-ldflags","-s -w","-o","pro.mira/"+out,"./service"],{GOOS,GOARCH});
}
if(process.platform!=="win32") chmodSync("pro.mira/orbit",0o755);
