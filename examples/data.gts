import std from "std:io";
import std from "std:json";

let person = {
    "name": "geats",
    "version": "0.1.0",
    "features": ["functions", "arrays", "objects"]
};

std.io.print(std.json.encode(person));
