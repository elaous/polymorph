# AWS SDK example

[blob.poly](blob.poly) declares an S3 upload once, with one native block for each SDK: Go, TypeScript, Python, Rust
and C#. The function around it checks the bucket name the same way in every language.

```sh
./test.sh
```

The script generates the code, then each program uploads to [fake_s3.py](fake_s3.py), a local stand-in: one upload
that succeeds, one that S3 refuses and one with a bad bucket name. No AWS account or network access to AWS is
involved, though each package manager downloads its SDK. It needs `go`, `python3`, `node`, `npm`, `cargo` and
`dotnet`.

There is no C++ block here. The AWS SDK for C++ has to be built from source, which takes too long for this check.
The C++ host output is tested with the standard library instead, in `fn/conformance`.
