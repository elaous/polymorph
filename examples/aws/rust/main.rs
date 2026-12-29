//! Calls a local S3 stand-in through the generated code.

mod blob;
mod blob_native;

use aws_sdk_s3::config::{BehaviorVersion, Credentials, Region};
use aws_sdk_s3::error::ProvideErrorMetadata;
use aws_sdk_s3::error::SdkError;
use aws_sdk_s3::operation::put_object::PutObjectError;

#[tokio::main(flavor = "current_thread")]
async fn main() {
    let config = aws_sdk_s3::Config::builder()
        .behavior_version(BehaviorVersion::latest())
        .region(Region::new("us-east-1"))
        .endpoint_url(std::env::var("S3_ENDPOINT").expect("S3_ENDPOINT"))
        .force_path_style(true)
        .credentials_provider(Credentials::new("test", "test", None, None, "test"))
        .build();
    let store = blob_native::BlobStoreNative::new(aws_sdk_s3::Client::from_conf(config));

    let etag = blob::upload(&store, "reports", "a.txt", b"hello").await.expect("upload");
    let digest = md5::compute(b"/reports/a.txt\nhello");
    assert_eq!(etag, format!("\"{digest:x}\""));

    let refused = blob::upload(&store, "denied", "a.txt", b"hello").await.unwrap_err();
    let refused = refused.downcast_ref::<SdkError<PutObjectError>>().expect("an SDK error");
    assert_eq!(refused.code(), Some("AccessDenied"));

    assert!(blob::upload(&store, "ab", "a.txt", b"hello").await.is_err());
    println!("rust: ok");
}
