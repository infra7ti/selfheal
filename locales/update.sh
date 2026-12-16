#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Christian Tosta
# SPDX-License-Identifier: GPL-3.0-only

set -euo pipefail

PO_DIR=$(dirname "$(readlink -f "${BASH_SOURCE[0]}")")
PROJECT_ROOT=$(cd "${PO_DIR}/.." && pwd)

cd "${PROJECT_ROOT}"

PACKAGE_NAME=$(basename "${PROJECT_ROOT}")
PACKAGE_VERSION=$(git describe --tags --always --dirty 2>/dev/null || echo "0.0.0-dev")

GO_FILES=(main.go)
while IFS= read -r file; do
    GO_FILES+=("${file}")
done < <(find internal/selfheal -type f -name '*.go' | sort)

POT_FILE="${PO_DIR}/${PACKAGE_NAME}.pot"

GIT_DIR=/dev/null \
xgettext \
    --package-name="${PACKAGE_NAME}" \
    --package-version="${PACKAGE_VERSION}" \
    --language=C \
    --from-code=UTF-8 \
    --keyword=tr \
    --output="${POT_FILE}" \
    "${GO_FILES[@]}"

for po_file in "${PO_DIR}"/*.po; do
    [ -e "${po_file}" ] || continue
    echo -n "Updating $(basename "${po_file}"): "
    msgmerge --update --backup=none "${po_file}" "${POT_FILE}"
    msgattrib --no-obsolete -o "${po_file}" "${po_file}"
    msgfmt --check --statistics -o /dev/null "${po_file}"
done
