# Changelog

## [1.2.0](https://github.com/confstack/terraform-provider-confstack/compare/v1.1.1...v1.2.0) (2026-12-03)


### Features

* validate resolved config against a JSON Schema ([#47](https://github.com/confstack/terraform-provider-confstack/issues/47)) ([2a938b9](https://github.com/confstack/terraform-provider-confstack/commit/2a938b99d5807c9a62e7765ff2dddecaeb9e6ecc))


### Bug Fixes

* keep YAML scalars intact when mapping to Terraform ([#50](https://github.com/confstack/terraform-provider-confstack/issues/50)) ([6f2c4aa](https://github.com/confstack/terraform-provider-confstack/commit/6f2c4aa2674be4264ca584e33b3c4c0dbb515877))

## [1.1.1](https://github.com/confstack/terraform-provider-confstack/compare/v1.1.0...v1.1.1) (2026-05-06)


### Bug Fixes

* **template:** support inline var/secret concatenation in YAML values ([#17](https://github.com/confstack/terraform-provider-confstack/issues/17)) ([46ae921](https://github.com/confstack/terraform-provider-confstack/commit/46ae92192792f443fbf90e0ea05c891be240165f))

## [1.1.0](https://github.com/confstack/terraform-provider-confstack/compare/v1.0.0...v1.1.0) (2026-04-09)


### Features

* **layers:** glob pattern support with ** recursive matching ([#6](https://github.com/confstack/terraform-provider-confstack/issues/6)) ([8b28186](https://github.com/confstack/terraform-provider-confstack/commit/8b28186f4a38231bc4e507d6f0c74976736488fe))

## 1.0.0 (2026-04-05)


### Features

* initial production-ready release with CI/CD and docs ([8d2cc6c](https://github.com/confstack/terraform-provider-confstack/commit/8d2cc6c2dacdeb68c874467cf1da904b06086074))
* replace convention-based discovery with user-defined layers ([ef580fb](https://github.com/confstack/terraform-provider-confstack/commit/ef580fb7ef3242345c16ea84144a5022f032e80b))
