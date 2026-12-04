import std from "std:fs";
import std from "std:io";

let message = "ditulis oleh geats";
std.fs.writeFile("output/message.txt", message);

if std.fs.exists("output/message.txt") {
    std.io.print(std.fs.readFile("output/message.txt"));
}
