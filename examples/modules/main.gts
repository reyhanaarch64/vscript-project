import std from "std:io";
import { add as sum, greeting } from "./math";

std.io.print(greeting("geats"));
std.io.print("2 + 3 =", sum(2, 3));
