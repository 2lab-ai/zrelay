# zRelay 빌드와 배포

## APK 받기

GitHub의 **Actions → Build Android APK**에서 성공한 실행을 열고 **Artifacts → zRelay-APK**를 받는다. 압축을 풀면 설치 파일과 같은 이름의 SHA-256 파일이 있다. 임시 키로 서명한 파일은 `zRelay-test.apk`, 고정 키로 서명한 파일은 `zRelay.apk`다.

임시 키는 빌드가 끝나면 폐기된다. 다른 서명으로 설치된 버전은 Android에서 덮어쓸 수 없다. 기존 앱을 제거하면 앱의 로컬 데이터도 지워진다. 설치된 앱을 계속 업데이트하려면 최초 설치부터 동일한 고정 키를 사용한다.

## 로컬 빌드

Linux x86-64, Bash 4 이상, JDK 17 또는 21, Android SDK 명령줄 도구, zip, OpenSSL과 GNU coreutils를 사용한다. `ANDROID_HOME`은 SDK 루트로, `JAVA_HOME`은 JDK 루트로 설정한다.

```bash
"$ANDROID_HOME/cmdline-tools/latest/bin/sdkmanager" 'platforms;android-35' 'build-tools;35.0.0'
bash scripts/build.sh
(cd out && sha256sum -c zRelay*.apk.sha256)
```

스크립트는 두 JVM 테스트를 실행한 뒤 리소스와 코드를 컴파일한다. DEX 변환, 정렬, 서명, 서명 검증, 체크섬 검사를 모두 통과하면 `out/`에 결과를 남긴다. SDK를 설치한 후 로컬 빌드에는 네트워크가 필요 없다. 이 테스트로 실기기 Wi-Fi 동작이나 이동통신사의 데이터 집계를 검증할 수는 없다.

별도로 실행하려면 `bash scripts/build.sh assemble`로 테스트와 조립을 마친 뒤 `bash scripts/build.sh sign`을 실행한다. 기본 버전은 매니페스트를 따른다. 아래처럼 숫자 버전과 표시 버전을 변경할 수 있다.

```bash
VERSION_CODE=1002 VERSION_NAME=0.1.1 bash scripts/build.sh
```

## 자동 빌드

- 모든 푸시, PR, 수동 실행에서 빌드한다. 산출물은 14일 동안 보관한다.
- CI의 숫자 버전은 워크플로 실행 번호에 1000을 더한 값이다. 재실행은 같은 번호를 유지한다. 버전 태그 `v0.1.1`을 푸시하면 표시 버전이 `0.1.1`이 되고 GitHub Release에 APK와 해시가 첨부된다. 태그는 `v` 다음에 숫자로 시작하며 영문, 숫자, 점, 하이픈, 밑줄, 더하기 기호만 사용한다.
- 임시 서명이나 하이픈을 포함한 버전은 사전 릴리스로 게시한다. 릴리스 작업만 저장소 쓰기 권한을 요청한다. 조직에서 GitHub Actions와 릴리스 쓰기 권한을 허용해야 한다. 이미 존재하는 릴리스는 자동 덮어쓰지 않는다.

## 고정 서명 키 선택 사항

서명 키는 저장소 밖에 만들고 별도로 백업한다. 아래 명령은 비밀번호를 대화형으로 입력받는다.

```bash
keytool -genkeypair -keystore "$HOME/zrelay.p12" -storetype PKCS12 \
  -alias zrelay -keyalg RSA -keysize 3072 -validity 10000 -dname 'CN=zRelay'
```

GitHub 저장소의 **Settings → Secrets and variables → Actions**에 다음 값을 등록한다. 로컬에서 서명할 때는 같은 이름의 환경 변수를 사용한다.

| 이름 | 값 |
| --- | --- |
| ZRELAY_KEYSTORE_B64 | 키 저장소 파일의 한 줄 Base64 |
| ZRELAY_STORE_PASSWORD | 저장소 비밀번호 |
| ZRELAY_KEY_ALIAS | 키 별칭. 예시는 `zrelay` |
| ZRELAY_KEY_PASSWORD | 개별 키 비밀번호가 다를 때만 설정 |

GitHub CLI로 키 파일을 터미널에 출력하지 않고 등록할 수 있다. 아래 예시는 인증된 관리자가 저장소 루트에서 실행한다. 비밀번호는 입력 프롬프트에서 제공한다.

```bash
base64 -w0 "$HOME/zrelay.p12" | gh secret set ZRELAY_KEYSTORE_B64
gh secret set ZRELAY_STORE_PASSWORD
gh secret set ZRELAY_KEY_ALIAS --body zrelay
```

고정 서명은 main 브랜치와 v로 시작하는 버전 태그의 서명 단계에서만 사용한다. PR 실행에는 서명 키를 전달하지 않는다. 일부 값만 설정하면 빌드가 실패하므로 필수 항목 세 개를 모두 등록한다. 서명 키를 쓰는 저장소는 워크플로 변경과 태그 생성 권한을 신뢰하는 유지관리자로 제한한다.
