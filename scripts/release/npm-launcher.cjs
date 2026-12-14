#!/usr/bin/env node
"use strict";
// No install-time scripts, network access, shell expansion or provider credentials.
const fs = require("node:fs");
const path = require("node:path");
const crypto = require("node:crypto");
const { spawn } = require("node:child_process");
const pkg = require("./package.json");
const pins = require("./pins.json");
const target = ({linux:"linux",darwin:"darwin",win32:"windows"})[process.platform] +
  "-" + ({x64:"amd64",arm64:"arm64"})[process.arch];
function fail(message) { console.error("pul: " + message); process.exit(1); }
const pin = pins.targets[target];
if (!pin) fail("unsupported platform: " + process.platform + "/" + process.arch);
let dir;
try {
  dir = path.dirname(require.resolve(pin.name + "/package.json", {paths:[__dirname]}));
  const meta = JSON.parse(fs.readFileSync(path.join(dir,"package.json"),"utf8"));
  if (meta.name !== pin.name || meta.version !== pkg.version || meta.version !== pins.version)
    throw Error("package identity");
  for (const [name, digest] of Object.entries(pin.files)) {
    const file = path.join(dir,name);
    const stat = fs.lstatSync(file);
    if (!stat.isFile() || stat.size > 128 * 1024 * 1024 ||
        crypto.createHash("sha256").update(fs.readFileSync(file)).digest("hex") !== digest)
      throw Error("package integrity");
  }
  const release = JSON.parse(fs.readFileSync(path.join(dir,"release.json"),"utf8"));
  if (release.version !== pins.version || release.commit !== pins.commit || release.target !== target)
    throw Error("release identity");
} catch (_) {
  fail("missing or invalid platform package; reinstall the exact trusted PUL package with optional dependencies enabled");
}
const binary = path.join(dir, process.platform === "win32" ? "pul.exe" : "pul");
const child = spawn(binary, process.argv.slice(2), {stdio:"inherit", shell:false, windowsHide:false});
child.on("error", () => fail("native executable could not start"));
child.on("exit", (code, signal) => {
  process.exitCode = code === null ? (signal === "SIGINT" ? 130 : signal === "SIGTERM" ? 143 : 1) : code;
});
if (process.platform !== "win32") {
  for (const signal of ["SIGINT","SIGTERM"]) process.on(signal, () => {if (child.exitCode === null && child.signalCode === null) child.kill(signal);});
}
