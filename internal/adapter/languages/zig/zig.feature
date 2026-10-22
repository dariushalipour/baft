Feature: Zig language adapter integration with architecture check

  Scenario: A relative @import across nodes without an edge is a violation
    Given a fresh workspace at "/Users/jane/shop" with this layout:
      """tree
      ├─ build.zig.zon
      ├─ BAFT.md
      └─ src/
         ├─ app/
         │  └─ order.zig
         └─ domain/
            └─ model.zig
      """
    Given file "build.zig.zon" has content '.{ .name = .shop, .version = "0.0.0" }'
    Given file "BAFT.md" has content:
      """config
      ```mermaid
      flowchart TD
        app["src/app/&ast;&ast;"]
        domain["src/domain/&ast;&ast;"]
      ```
      """
    Given file "src/app/order.zig" has content:
      """zig
      const model = @import("../domain/model.zig");
      """
    Given file "src/domain/model.zig" has content "pub const Model = struct {};"
    Given the check uses the "zig" language adapter
    When the check runs from "/Users/jane/shop"
    Then 1 capsule is discovered
    And 1 relation is examined
    And 0 errors and 1 violation are reported

  Scenario: A relative @import along a declared edge is allowed
    Given a fresh workspace at "/Users/jane/shop" with this layout:
      """tree
      ├─ build.zig.zon
      ├─ BAFT.md
      └─ src/
         ├─ app/
         │  └─ order.zig
         └─ domain/
            └─ model.zig
      """
    Given file "build.zig.zon" has content '.{ .name = .shop, .version = "0.0.0" }'
    Given file "BAFT.md" has content:
      """config
      ```mermaid
      flowchart TD
        app["src/app/&ast;&ast;"]
        domain["src/domain/&ast;&ast;"]
        app --> domain
      ```
      """
    Given file "src/app/order.zig" has content:
      """zig
      const model = @import("../domain/model.zig");
      """
    Given file "src/domain/model.zig" has content "pub const Model = struct {};"
    Given the check uses the "zig" language adapter
    When the check runs from "/Users/jane/shop"
    Then 1 capsule is discovered
    And 1 relation is examined
    And 0 errors and 0 violations are reported

  Scenario: Imports of std and named modules are external
    Given a fresh workspace at "/Users/jane/shop" with this layout:
      """tree
      ├─ build.zig.zon
      ├─ BAFT.md
      └─ src/
         └─ main.zig
      """
    Given file "build.zig.zon" has content '.{ .name = .shop, .version = "0.0.0" }'
    Given file "BAFT.md" has content:
      """config
      ```mermaid
      flowchart TD
        src["src/&ast;&ast;"]
      ```
      """
    Given file "src/main.zig" has content:
      """zig
      const std = @import("std");
      const http = @import("http");
      """
    Given the check uses the "zig" language adapter
    When the check runs from "/Users/jane/shop"
    Then 1 capsule is discovered
    And 0 relations are examined
    And 0 errors and 0 violations are reported

  Scenario: Build output under zig-out is not encountered
    Given a fresh workspace at "/Users/jane/shop" with this layout:
      """tree
      ├─ build.zig.zon
      ├─ BAFT.md
      ├─ src/
      │  └─ main.zig
      └─ zig-out/
         └─ gen.zig
      """
    Given file "build.zig.zon" has content '.{ .name = .shop, .version = "0.0.0" }'
    Given file "BAFT.md" has content:
      """config
      ```mermaid
      flowchart TD
        src["src/&ast;&ast;"]
      ```
      """
    Given file "src/main.zig" has content "pub fn main() void {}"
    Given file "zig-out/gen.zig" has content:
      """zig
      const main = @import("../src/main.zig");
      """
    Given the check uses the "zig" language adapter
    When the check runs from "/Users/jane/shop"
    Then 1 capsule is discovered
    And 1 file is encountered and 1 file is scanned
    And 0 errors and 0 violations are reported

  Scenario: A node may name a single file
    Given a fresh workspace at "/Users/jane/shop" with this layout:
      """tree
      ├─ build.zig.zon
      ├─ BAFT.md
      └─ src/
         ├─ main.zig
         └─ domain/
            └─ model.zig
      """
    Given file "build.zig.zon" has content '.{ .name = .shop, .version = "0.0.0" }'
    Given file "BAFT.md" has content:
      """config
      ```mermaid
      flowchart TD
        main["src/main.zig"]
        domain["src/domain/&ast;&ast;"]
        main --> domain
      ```
      """
    Given file "src/main.zig" has content:
      """zig
      const model = @import("domain/model.zig");
      """
    Given file "src/domain/model.zig" has content "pub const Model = struct {};"
    Given the check uses the "zig" language adapter
    When the check runs from "/Users/jane/shop"
    Then 1 capsule is discovered
    And 1 relation is examined
    And 0 errors and 0 violations are reported
