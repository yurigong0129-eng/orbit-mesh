// Rebuild the public distribution from the repository root. No downloads or
// private workspace inputs. Needs Node.js and Go on PATH.
import { readFileSync, writeFileSync, chmodSync, mkdirSync } from "node:fs";
import { execFileSync } from "node:child_process";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";

// The source branch stores the recording in seven text chunks to fit the
// upload size limit. A packaged tag needs only the self-contained page.
const ui = "pro.mira/ui/orbit.html";
const template = readFileSync(ui, "utf8");
const marker = "__ORBIT_TRACK__";
const embedded = template.match(/data:audio\/mpeg;base64,([A-Za-z0-9+/=]+)"/);
const track = embedded?.[1] ?? Array.from({length:7}, (_, i) =>
  readFileSync("music/track-" + (i + 1) + ".b64", "utf8").trim()).join("");
const bytes = Buffer.from(track, "base64");
assert.equal(bytes.toString("base64") === track, true, "Invalid soundtrack encoding");
assert.equal(createHash("sha256").update(bytes).digest("hex"),
  "f890c3da6a4923df9ace909c3f0b1487e45f269b9a7fe440647b862d2017b67b", "Soundtrack mismatch");
if (!embedded) {
  assert.equal(template.split(marker).length, 2);
  writeFileSync(ui, template.replace(marker, () => track));
}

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
