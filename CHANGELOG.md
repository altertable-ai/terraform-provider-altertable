# Changelog

## [0.6.0](https://github.com/altertable-ai/terraform-provider-altertable/compare/v0.5.0...v0.6.0) (2026-12-18)


### Features

* **access_policy:** add access policy and access policy binding resources ([fff97bf](https://github.com/altertable-ai/terraform-provider-altertable/commit/fff97bff9c9342b8f5113d1e278685e87e4e2b69))
* **access_policy:** add access policy and access policy binding resources ([e161e8e](https://github.com/altertable-ai/terraform-provider-altertable/commit/e161e8ed7072d1b1d4093bd63c733b20e7d50151))
* **access_policy:** add visibility_allowlist blocks ([4d286ce](https://github.com/altertable-ai/terraform-provider-altertable/commit/4d286cec032380eef41ddd65e7d4b3da7f64e30a))
* **access_policy:** add visibility_allowlist blocks ([e7abb75](https://github.com/altertable-ai/terraform-provider-altertable/commit/e7abb758ba39a4118597d0ace6e5195572ea488b))

## [0.5.0](https://github.com/altertable-ai/terraform-provider-altertable/compare/v0.4.0...v0.5.0) (2026-12-09)


### ⚠ BREAKING CHANGES

* **catalog:** bucket_tables_config drops file_format, and tables is now a map of objects instead of a JSON string. Rewrite

### Features

* **role_set:** support importing role sets ([2a73245](https://github.com/altertable-ai/terraform-provider-altertable/commit/2a732452450ae7760c5a951823fa0f4f77fbfbbd))
* **role_set:** support importing role sets ([509b14e](https://github.com/altertable-ai/terraform-provider-altertable/commit/509b14e19248dc152bd2d58abb0a0d7d60a4b8f1))


### Bug Fixes

* **catalog:** send bucket_tables tables in the API's per-table path and file_format shape ([ef98894](https://github.com/altertable-ai/terraform-provider-altertable/commit/ef98894f18b4b911c3a4b3c8322e336bd9398a4b))
* **catalog:** use the API's connection engine names and require Glue default_schema ([ccfaea4](https://github.com/altertable-ai/terraform-provider-altertable/commit/ccfaea4d66e3005761651eb42b8dd4557b93e850))

## [0.4.0](https://github.com/altertable-ai/terraform-provider-altertable/compare/v0.3.1...v0.4.0) (2026-12-07)


### ⚠ BREAKING CHANGES

* storage_provider is now required on altertable_environment.

### Features

* let buckets authenticate by assuming an IAM role ([89287b4](https://github.com/altertable-ai/terraform-provider-altertable/commit/89287b4454bd59577e8a0e97c18530385f0d2f75))
* let buckets authenticate by assuming an IAM role ([f41bae5](https://github.com/altertable-ai/terraform-provider-altertable/commit/f41bae56e881d35bbc996514519da3f9b1ce987e))
* manage tasks with altertable_task ([4322f78](https://github.com/altertable-ai/terraform-provider-altertable/commit/4322f7858b21d0780940ddaf5bf7837e4098e3b1))
* manage tasks with altertable_task ([aa445d4](https://github.com/altertable-ai/terraform-provider-altertable/commit/aa445d4504fdb0e34490349ecb3e50524b9cddc8))
* require storage_provider and expose AI/storage settings on environments ([4dad206](https://github.com/altertable-ai/terraform-provider-altertable/commit/4dad2066e5d1a47c2d3c89ae422e3702a69d0d60))


### Bug Fixes

* **deps:** bump golang.org/x/crypto and google.golang.org/grpc ([c81863a](https://github.com/altertable-ai/terraform-provider-altertable/commit/c81863aef476369ea6fbd1fa897c725794d5043d))
* **deps:** resolve Dependabot alerts for x/crypto and grpc ([9e19be0](https://github.com/altertable-ai/terraform-provider-altertable/commit/9e19be0cae3796236f90688ca8c7fe2f2b88ba07))

## [0.3.1](https://github.com/altertable-ai/terraform-provider-altertable/compare/v0.3.0...v0.3.1) (2026-07-16)


### Bug Fixes

* **ci:** use draft releases for immutable releases support ([2c74f74](https://github.com/altertable-ai/terraform-provider-altertable/commit/2c74f7467f0da2e71606144d5cea3c268ebda633))
* **ci:** use draft releases for immutable releases support ([41f8224](https://github.com/altertable-ai/terraform-provider-altertable/commit/41f822493479bfc55a61e0d16f5ed8879474061d))

## [0.3.0](https://github.com/altertable-ai/terraform-provider-altertable/compare/v0.2.0...v0.3.0) (2026-07-16)


### Features

* add user resource ([d4db617](https://github.com/altertable-ai/terraform-provider-altertable/commit/d4db6176d359353d74a8c638d374683fe9c4e1f2))
* add user resource ([eceaf19](https://github.com/altertable-ai/terraform-provider-altertable/commit/eceaf19ab829d3de136d15e84aa6da46b382f670))


### Bug Fixes

* make environment resource provider_region mandatory ([4545311](https://github.com/altertable-ai/terraform-provider-altertable/commit/45453111d262cdaca0230d6a56c01b60af62c2bb))
* make environment resource provider_region mandatory ([8a58add](https://github.com/altertable-ai/terraform-provider-altertable/commit/8a58addde18f664efc1bbfdf1fa86b23e93578ef))
* provider produced inconsistent result after apply because of updated_at ([af2488a](https://github.com/altertable-ai/terraform-provider-altertable/commit/af2488a0da92188518d01ae3b64e574854ca0cd6))
* provider produced inconsistent result after apply because of updated_at ([c83f4b7](https://github.com/altertable-ai/terraform-provider-altertable/commit/c83f4b7f4a67f3fe0345bcae20a4852697d68809))
