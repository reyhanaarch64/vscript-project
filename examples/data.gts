import std from "std:json";

let person = {
    "name": "geats",
    "version": "0.1.0",
    "features": ["functions", "arrays", "objects"]
};

print(std.json.encode(person));
