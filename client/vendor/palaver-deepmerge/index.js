// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later
//
// Replaces deepmerge 4.3.1 for its one caller, mergeConfigs in
// @sveltejs/vite-plugin-svelte. GHSA-gcqx-w48m-w2h4 has no patched release.
// Same results, except that prototype keys are never copied.

/** @typedef {Record<PropertyKey, unknown>} Mergeable */
/** @typedef {{ arrayMerge: (target: unknown[], source: unknown[], options: Options) => unknown }} Options */

const UNSAFE_KEYS = new Set(["__proto__", "constructor", "prototype"]);
const REACT_ELEMENT = Symbol.for("react.element");

/**
 * @param {unknown} value
 * @returns {value is Mergeable}
 */
function isMergeable(value) {
  if (value === null || typeof value !== "object") return false;
  const tag = Object.prototype.toString.call(value);
  if (tag === "[object RegExp]" || tag === "[object Date]") return false;
  return !("$$typeof" in value && value.$$typeof === REACT_ELEMENT);
}

/** @param {Mergeable} object */
function keysOf(object) {
  return Reflect.ownKeys(object).filter(
    (key) => !(typeof key === "string" && UNSAFE_KEYS.has(key)) && Object.prototype.propertyIsEnumerable.call(object, key),
  );
}

/**
 * Inherited or non-enumerable in the target: never merged into.
 * @param {Mergeable} target
 * @param {string | symbol} key
 */
function isUnsafe(target, key) {
  return key in target && !(Object.hasOwn(target, key) && Object.prototype.propertyIsEnumerable.call(target, key));
}

/**
 * @param {unknown} value
 * @param {Options} options
 * @returns {unknown}
 */
function clone(value, options) {
  return isMergeable(value) ? deepmerge(Array.isArray(value) ? [] : {}, value, options) : value;
}

/**
 * @param {Mergeable} target
 * @param {Mergeable} source
 * @param {Options} options
 */
function mergeObject(target, source, options) {
  /** @type {Mergeable} */
  const destination = {};
  for (const key of keysOf(target)) destination[key] = clone(target[key], options);
  for (const key of keysOf(source)) {
    if (isUnsafe(target, key)) continue;
    destination[key] =
      key in target && isMergeable(source[key])
        ? deepmerge(target[key], source[key], options)
        : clone(source[key], options);
  }
  return destination;
}

/**
 * @param {unknown} target
 * @param {unknown} source
 * @param {Options} options
 * @returns {unknown}
 */
export default function deepmerge(target, source, options) {
  if (Array.isArray(source) && Array.isArray(target)) return options.arrayMerge(target, source, options);
  if (Array.isArray(source) || Array.isArray(target) || !isMergeable(source)) return clone(source, options);
  return mergeObject(isMergeable(target) ? target : {}, source, options);
}
