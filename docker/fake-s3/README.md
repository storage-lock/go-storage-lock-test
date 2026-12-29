# fake-s3：用于验证 S3 族存储实现的最小 S3 兼容服务

S3 族的 16 个存储仓（s3/minio/ceph/glusterfs/hdfs/juicefs/kodo/ks3/leofs/moosefs/
object-based/obs/qingcloud/riak-s2/uss/zenko）都依赖一个 S3 兼容端点才能跑真实语义测试。
Docker Hub 上的 MinIO 镜像在部分网络下拉不到，这个单文件服务就是为了绕开这个依赖。

## 用法

```bash
cd go-storage-lock-test/docker/fake-s3
go build -o /tmp/fake-s3 .
/tmp/fake-s3 .            # 默认监听 127.0.0.1:9000（可用 FAKE_S3_ADDR 覆盖）

# 然后按 S3 族测试的环境变量约定指向它
export STORAGE_LOCK_S3_ENDPOINT=127.0.0.1:9000
# 需要让 docker 里的客户端访问时：FAKE_S3_ADDR=0.0.0.0:9000 /tmp/fake-s3 . （仅限一次性本地测试）
export STORAGE_LOCK_S3_ACCESS_KEY=minioadmin
export STORAGE_LOCK_S3_SECRET_KEY=minioadmin
```

## 实现了什么

只实现锁测试真正用到的部分，但**条件写是原子的**——这是被测实现的正确性前提：

| 请求 | 用途 |
|---|---|
| `HEAD /{bucket}` | BucketExists |
| `PUT /{bucket}` | MakeBucket |
| `PUT /{bucket}/{key}` | PutObject，支持 `If-None-Match: *` 与 `If-Match: <etag>` |
| `GET /{bucket}/{key}` | GetObject |
| `HEAD /{bucket}/{key}` | StatObject |
| `DELETE /{bucket}/{key}` | RemoveObject |
| `GET /{bucket}?list-type=2` | ListObjectsV2 |

条件不满足时返回 S3 标准的 `412 PreconditionFailed`；条件判断与写入在同一临界区内完成。
另外处理了 minio-go 默认使用的 `aws-chunked` 流式签名编码。

**这是测试替身**：不做鉴权、分片、版本控制，不要用于任何真实场景。
