// Calls a local S3 stand-in through the generated code.
using System;
using System.Security.Cryptography;
using System.Text;
using Amazon.Runtime;
using Amazon.S3;
using Blob.V1;
using Functions = Blob.V1.Blob;

var store = new BlobStoreNative(new AmazonS3Client(
    new BasicAWSCredentials("test", "test"),
    new AmazonS3Config
    {
        ServiceURL = Environment.GetEnvironmentVariable("S3_ENDPOINT"),
        AuthenticationRegion = "us-east-1",
        ForcePathStyle = true,
    }));
var body = Encoding.UTF8.GetBytes("hello");

var digest = Convert.ToHexString(MD5.HashData(Encoding.UTF8.GetBytes("/reports/a.txt\nhello")));
var etag = await Functions.UploadAsync(store, "reports", "a.txt", body);
Check(etag == $"\"{digest.ToLowerInvariant()}\"", $"upload gave {etag}");
try
{
    await Functions.UploadAsync(store, "denied", "a.txt", body);
    Check(false, "a refused upload succeeded");
}
catch (AmazonS3Exception error)
{
    Check(error.ErrorCode == "AccessDenied", error.ErrorCode);
}
try
{
    await Functions.UploadAsync(store, "ab", "a.txt", body);
    Check(false, "a short bucket name was accepted");
}
catch (ArgumentException)
{
}
Console.WriteLine("csharp: ok");

static void Check(bool ok, string problem)
{
    if (!ok)
    {
        throw new InvalidOperationException(problem);
    }
}
