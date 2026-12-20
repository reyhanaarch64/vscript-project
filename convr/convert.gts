#!/usr/bin/env geats

import std from "std:fs";
import std from "std:json";
import std from "std:yaml";
import std from "std:csv";
import std from "std:xml";
import std from "std:os";
import std from "std:string";

function printHelp() {
    print("Geats Multi-Format Converter (JSON <-> YAML <-> CSV <-> XML)");
    print("Penggunaan:");
    print("  geats convert.gts --i <file_input> -o <file_output> [--number-cols kolom1,kolom2]");
    print("");
    print("Contoh:");
    print("  geats convert.gts --i data.csv -o data.json");
    print("  geats convert.gts --i data.csv -o data.xml");
    print("  geats convert.gts --i data.csv -o data.yaml --number-cols jumlah,total_harga");
    print("  geats convert.gts --i data.xml -o hasil.csv");
    print("  geats convert.gts --i config.yaml -o config.json");
}

function getExt(filename) {
    let parts = std.string.split(filename, ".");
    if parts.length < 2 {
        return "";
    }
    return std.string.lower(parts[parts.length - 1]);
}

// Konversi pohon XML ke data Geats (Array/Object)
function xmlNodeToData(node) {
    if hasKey(node, "text") {
        return std.string.trim(node.text);
    }

    let elemChildren = [];
    let textContent = "";

    for _, child in node.children {
        if hasKey(child, "text") {
            let trimmed = std.string.trim(child.text);
            if trimmed != "" {
                textContent += trimmed;
            }
        } else {
            push(elemChildren, child);
        }
    }

    if elemChildren.length == 0 {
        return textContent;
    }

    // Cek apakah semua child punya tag yang sama (menandakan list/array)
    let firstTag = elemChildren[0].name;
    let allSameTag = elemChildren.length > 1;
    for _, c in elemChildren {
        if c.name != firstTag {
            allSameTag = false;
        }
    }

    if allSameTag {
        let list = [];
        for _, c in elemChildren {
            push(list, xmlNodeToData(c));
        }
        return list;
    }

    let obj = {};
    for _, c in elemChildren {
        obj[c.name] = xmlNodeToData(c);
    }
    return obj;
}

// Konversi data Geats (Array/Object/Scalar) ke pohon XML
function dataToXmlNode(tagName, val) {
    let t = typeOf(val);
    if t == "array" {
        let children = [];
        for _, item in val {
            push(children, dataToXmlNode("item", item));
        }
        return {
            "name": tagName,
            "namespace": "",
            "attributes": {},
            "children": children
        };
    }
    if t == "object" {
        let children = [];
        for k, v in val {
            push(children, dataToXmlNode(k, v));
        }
        return {
            "name": tagName,
            "namespace": "",
            "attributes": {},
            "children": children
        };
    }

    let textVal = "";
    if val != null {
        textVal = `${val}`;
    }
    return {
        "name": tagName,
        "namespace": "",
        "attributes": {},
        "children": [{ "text": textVal }]
    };
}

function elementChildren(node) {
    let result = [];
    for _, child in node.children {
        if !hasKey(child, "text") {
            push(result, child);
        }
    }
    return result;
}

function rejectMixedXMLText(node) {
    if elementChildren(node).length == 0 {
        return;
    }
    for _, child in node.children {
        if hasKey(child, "text") && std.string.trim(child.text) != "" {
            throw `Elemen XML '${node.name}' memiliki text campuran yang tidak didukung sebagai tabel`;
        }
    }
}

function xmlNodeToTable(rootNode, numberColumns) {
    let rootChildren = elementChildren(rootNode);
    rejectMixedXMLText(rootNode);
    if rootChildren.length == 0 {
        throw "Konversi XML ke tabel membutuhkan elemen anak";
    }

    let sameTag = true;
    for _, child in rootChildren {
        if child.name != rootChildren[0].name {
            sameTag = false;
        }
    }
    let firstRowFields = elementChildren(rootChildren[0]);
    let rowNodes = [];
    let headerNodes = [];
    if sameTag && firstRowFields.length > 0 {
        rowNodes = rootChildren;
        headerNodes = firstRowFields;
    } else {
        rowNodes = [rootNode];
        headerNodes = rootChildren;
    }

    let headers = [];
    for _, field in headerNodes {
        push(headers, field.name);
    }
    let rows = [];
    for rowIndex, rowNode in rowNodes {
        rejectMixedXMLText(rowNode);
        let fields = elementChildren(rowNode);
        if fields.length != headers.length {
            throw `Baris XML ${rowIndex + 1} memiliki kolom yang tidak konsisten`;
        }
        let row = {};
        for fieldIndex, field in fields {
            if field.name != headers[fieldIndex] {
                throw `Urutan kolom XML tidak konsisten pada baris ${rowIndex + 1}`;
            }
            if elementChildren(field).length != 0 {
                throw `Kolom XML '${field.name}' harus berisi nilai scalar`;
            }
            row[field.name] = xmlNodeToData(field);
        }
        push(rows, row);
    }
    let table = { "headers": headers, "rows": rows };
    if numberColumns.length > 0 {
        return std.csv.castTable(table, { "numberColumns": numberColumns });
    }
    return table;
}

function parseByExt(content, ext, outExt, numberColumns) {
    if ext == "json" {
        return std.json.decode(content);
    }
    if ext == "yaml" || ext == "yml" {
        if outExt == "csv" {
            return std.yaml.parseTable(content);
        }
        return std.yaml.parse(content);
    }
    if ext == "csv" {
        if numberColumns.length > 0 {
            return std.csv.parseTable(content, { "numberColumns": numberColumns });
        }
        return std.csv.parseTable(content);
    }
    if ext == "xml" {
        let rootNode = std.xml.parse(content);
        if outExt == "csv" {
            return xmlNodeToTable(rootNode, numberColumns);
        }
        return xmlNodeToData(rootNode);
    }
    throw `Format input '.${ext}' tidak didukung (gunakan json, yaml, csv, atau xml)`;
}

function tableToXmlNode(table) {
    let items = [];
    for _, row in table.rows {
        let fields = [];
        for _, header in table.headers {
            push(fields, dataToXmlNode(header, row[header]));
        }
        push(items, {
            "name": "item",
            "namespace": "",
            "attributes": {},
            "children": fields
        });
    }
    return {
        "name": "root",
        "namespace": "",
        "attributes": {},
        "children": items
    };
}

function encodeByExt(data, ext, tableMode) {
    if ext == "json" {
        if tableMode {
            return std.json.encode(data.rows);
        }
        return std.json.encode(data);
    }
    if ext == "yaml" || ext == "yml" {
        if tableMode {
            return std.yaml.encodeTable(data);
        }
        return std.yaml.encode(data);
    }
    if ext == "xml" {
        if tableMode {
            return std.xml.encode(tableToXmlNode(data)) + "\n";
        }
        let xmlTree = dataToXmlNode("root", data);
        return std.xml.encode(xmlTree) + "\n";
    }
    if ext == "csv" {
        if tableMode {
            return std.csv.encodeTable(data);
        }
        let rows = data;
        // Jika berasal dari XML single-item atau wrapper object, cari array di dalamnya
        if typeOf(data) == "object" {
            let objKeys = keys(data);
            if objKeys.length == 1 && typeOf(data[objKeys[0]]) == "array" {
                rows = data[objKeys[0]];
            } else {
                rows = [data];
            }
        }
        if typeOf(rows) != "array" {
            throw "Konversi ke CSV membutuhkan data berupa Array of Objects";
        }
        if rows.length == 0 {
            return "";
        }
        if typeOf(rows[0]) != "object" {
            throw "Elemen data harus berupa Object agar bisa dijadikan kolom header CSV";
        }
        let headers = keys(rows[0]);
        return std.csv.encodeObjects(headers, rows);
    }
    throw `Format output '.${ext}' tidak didukung (gunakan json, yaml, csv, atau xml)`;
}

function parseFlags(args) {
    let inPath = "";
    let outPath = "";
    let numberColumns = [];
    let i = 0;

    while i < args.length {
        let arg = args[i];
        if arg == "-h" || arg == "--help" {
            printHelp();
            exit(0);
        }
        if arg == "--i" || arg == "-i" {
            if i + 1 >= args.length {
                throw "Flag --i membutuhkan nama file input";
            }
            inPath = args[i + 1];
            i += 2;
            continue;
        }
        if arg == "-o" || arg == "--o" {
            if i + 1 >= args.length {
                throw "Flag -o membutuhkan nama file output";
            }
            outPath = args[i + 1];
            i += 2;
            continue;
        }
        if arg == "--number-cols" {
            if i + 1 >= args.length {
                throw "Flag --number-cols membutuhkan daftar nama kolom";
            }
            for _, value in std.string.split(args[i + 1], ",") {
                let column = std.string.trim(value);
                if column == "" {
                    throw "Daftar --number-cols tidak boleh memiliki nama kolom kosong";
                }
                push(numberColumns, column);
            }
            i += 2;
            continue;
        }
        throw `Argumen tidak dikenal: '${arg}' (gunakan --i <input> -o <output>)`;
    }

    if inPath == "" || outPath == "" {
        throw "Wajib menyertakan flag --i <file_input> dan -o <file_output>";
    }

    return { "inFile": inPath, "outFile": outPath, "numberColumns": numberColumns };
}

function main() {
    let args = std.os.args();
    if args.length == 0 {
        printHelp();
        exit(1);
    }

    try {
        let opts = parseFlags(args);
        let inFile = opts.inFile;
        let outFile = opts.outFile;
        let numberColumns = opts.numberColumns;

        if !std.fs.exists(inFile) || !std.fs.isFile(inFile) {
            throw `File input '${inFile}' tidak ditemukan`;
        }

        let inExt = getExt(inFile);
        let outExt = getExt(outFile);

        if inExt == "" || outExt == "" {
            throw "File input dan output wajib memiliki ekstensi (.json, .yaml, .csv, atau .xml)";
        }

        let raw = std.fs.readFile(inFile);
        let tableMode = inExt == "csv" || ((inExt == "yaml" || inExt == "yml" || inExt == "xml") && outExt == "csv");
        let parsed = parseByExt(raw, inExt, outExt, numberColumns);
        let result = encodeByExt(parsed, outExt, tableMode);

        std.fs.writeFile(outFile, result);
        print(`[OK] ${inFile} (${inExt}) -> ${outFile} (${outExt})`);
    } catch (err) {
        let msg = err;
        if typeOf(err) == "object" && hasKey(err, "message") {
            msg = err.message;
        }
        print.err(`Error: ${msg}`);
        exit(1);
    }
}

main();
