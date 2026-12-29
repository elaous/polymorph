import { strict as assert } from "node:assert";
import { createHash } from "node:crypto";

import { S3Client } from "@aws-sdk/client-s3";

import { upload } from "./blob.js";
import { BlobStoreNative } from "./blob_native.js";

// Without it the SDK would call AWS.
assert.ok(process.env.S3_ENDPOINT, "S3_ENDPOINT is not set");

const store = new BlobStoreNative(
  new S3Client({
    region: "us-east-1",
    endpoint: process.env.S3_ENDPOINT,
    forcePathStyle: true,
    credentials: { accessKeyId: "test", secretAccessKey: "test" },
  }),
);
const body = new TextEncoder().encode("hello");

const want = createHash("md5").update("/reports/a.txt\nhello").digest("hex");
assert.equal(await upload(store, "reports", "a.txt", body), `"${want}"`);
await assert.rejects(upload(store, "denied", "a.txt", body), { name: "AccessDenied" });
await assert.rejects(upload(store, "ab", "a.txt", body), /3 to 63/);
console.log("typescript: ok");
