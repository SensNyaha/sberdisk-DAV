#!/usr/bin/env python3
"""Verify exported RO OCI/Docker image tar without Docker, network or secrets.

This validates archive integrity, every content-addressed blob, rootless
metadata and exact image tag. SHA-256 must still be independently TRUSTED.
"""
import argparse
import hashlib
import json
import pathlib
import re
import tarfile

REQUIRED_TAG="sberdisk-ro-webdav:v35-config-verified"
EXPECTED_FILE="sberdisk-ro-webdav-v36-linux-amd64.tar"
DIGEST=re.compile(r"^blobs/sha256/([0-9a-f]{64})$")


def sha256_stream(file):
    h=hashlib.sha256()
    while True:
        block=file.read(1024*1024)
        if not block:break
        h.update(block)
    return h.hexdigest()


def verify(path):
    path=pathlib.Path(path)
    if path.name!=EXPECTED_FILE:
        raise ValueError("unexpected image archive filename")
    manifest_path=path.with_name(path.name+".manifest.json")
    checksum_path=path.with_name(path.name+".sha256")
    m=json.loads(manifest_path.read_text(encoding="utf-8-sig"))
    if m.get("schema")!="sberdisk-ro-image-export-v36" or m.get("imageTag")!=REQUIRED_TAG or m.get("imagePlatform")!="linux/amd64" or m.get("runtimeUser")!="65532:65532":
        raise ValueError("untrusted release metadata")
    if m.get("archiveName")!=path.name or m.get("archiveBytes")!=path.stat().st_size:
        raise ValueError("archive identity/length differs from release manifest")
    with path.open("rb") as f:
        digest=sha256_stream(f)
    if digest.lower()!=str(m.get("sha256","")).lower():
        raise ValueError("release archive SHA-256 mismatch")
    recorded=checksum_path.read_text(encoding="ascii").strip().split()
    if len(recorded)!=2 or recorded[0].lower()!=digest.lower() or recorded[1]!=path.name:
        raise ValueError("untrusted checksum sidecar")
    with tarfile.open(path,"r:") as archive:
        members=archive.getmembers()
        names=[e.name for e in members if e.isfile()]
        if any(e.issym() or e.islnk() for e in members):
            raise ValueError("symlink or hardlink inside release archive")
        for e in members:
            parts=pathlib.PurePosixPath(e.name)
            if parts.is_absolute() or ".." in parts.parts:
                raise ValueError("unsafe archive path")
        if len(names)!=len(set(names)):
            raise ValueError("duplicate archive member")
        for key in ("manifest.json","index.json","oci-layout"):
            if key not in names:raise ValueError("missing OCI archive control file")
        index=json.load(archive.extractfile("index.json"))
        if index.get("schemaVersion")!=2 or not index.get("manifests"):
            raise ValueError("invalid OCI index")
        docker_manifest=json.load(archive.extractfile("manifest.json"))
        if len(docker_manifest)!=1 or docker_manifest[0].get("RepoTags")!=[REQUIRED_TAG]:
            raise ValueError("unexpected Docker image tag")
        config=docker_manifest[0].get("Config")
        layers=docker_manifest[0].get("Layers",[])
        if not config or not layers or config not in names:
            raise ValueError("missing image config or layers")
        blobs=0
        for name in names:
            mt=DIGEST.fullmatch(name)
            if not mt:continue
            with archive.extractfile(name) as f:
                actual=sha256_stream(f)
            if actual!=mt.group(1):
                raise ValueError("OCI blob SHA-256 mismatch")
            blobs+=1
        for name in [config,*layers]:
            if not DIGEST.fullmatch(name) or name not in names:
                raise ValueError("non-content-addressed image payload")
        # Docker Desktop can expose the IMAGE INDEX digest as .Id,
        # whereas classic Docker exposes the config digest. Both must
        # refer to content actually present in this verified archive.
        accepted_ids={"sha256:"+config.split("/")[-1]}
        accepted_ids.update(str(x.get("digest")) for x in index["manifests"])
        if m.get("imageId") not in accepted_ids:
            raise ValueError("image or index digest does not match release metadata")
        metadata=json.load(archive.extractfile(config))
        if metadata.get("os")!="linux" or metadata.get("architecture")!="amd64" or metadata.get("config",{}).get("User")!="65532:65532":
            raise ValueError("incorrect runtime identity or platform")
        for descriptor in index["manifests"]:
            if "sha256:"+str(descriptor.get("digest","")).removeprefix("sha256:") not in ["sha256:"+x.split("/")[-1] for x in names if DIGEST.fullmatch(x)]:
                raise ValueError("OCI manifest digest not included")
    return {"archiveSha256":digest.upper(),"archiveBytes":m["archiveBytes"],"verifiedOCIBlobs":blobs,"platform":"linux/amd64","runtimeUser":"65532:65532"}


def main():
    p=argparse.ArgumentParser()
    p.add_argument("archive",type=pathlib.Path)
    args=p.parse_args()
    try:result=verify(args.archive)
    except (OSError,KeyError,ValueError,tarfile.TarError,json.JSONDecodeError):
        p.exit(2,"V38_OFFLINE_IMAGE_RELEASE_VERIFICATION_FAILED\n")
    print("V38_FULL_OCI_BLOB_AND_ARCHIVE_SHA256_VERIFIED_PASS")
    print(json.dumps(result,sort_keys=True))


if __name__=="__main__":
    main()
